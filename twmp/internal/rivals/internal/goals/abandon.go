package goals

import (
	"context"
	"errors"
	"slices"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/knobs"
	"github.com/mrdon/twvault/twmp/internal/rivals/world"
)

// A found base (world/found.go). Below level 2 a planet's position is
// its only defence: anyone who knows where it is can land, claim it and
// empty its treasury. From level 2 it can still be dug out by whoever
// knows where it is and has the fighters. In QA a player found a
// rival's planet and the rival kept building it. A 1993 caller who
// found his base raided or his sector fighters hit would build again
// somewhere else, so the rival:
//
//   - stops investing in the found planet: no colonists, products,
//     money or fighters (it leaves the estate, world.Abandon). It stays
//     the rival's in the game, and counts for it in the wins as long as
//     it owns it;
//   - strips it while it is still its own: takes the treasury, and
//     ferries the colonists (and products, where there is room) to its
//     new planet (Strip);
//   - builds a new base away from the found one (chooseSite: Burned);
//   - if it raids planets, comes back to the old one every few days.
//     If someone has claimed it and built it up, it is a prize like any
//     other (Revisit, plunder.go).
//
// A reckless rival (Caution 0) shrugs and keeps building, as some
// players did.

// AbandonFound abandons the rival's planets that someone found, at
// login, when the night's mail has been read. It reports the planets it
// left.
func AbandonFound(w *world.World, p agent.Persona) []*world.Planet {
	if p.Caution() <= 0 {
		return nil
	}
	var out []*world.Planet
	for _, pl := range slices.Clone(w.Estate.Planets) {
		who, ok := w.Found(pl)
		if !ok {
			continue
		}
		why := "found"
		if who != "" {
			why = "found by " + who
		}
		w.Abandon(pl, why)
		out = append(out, pl)
	}
	return out
}

// stripTrips is the most trips the rival makes to strip one abandoned
// planet: the colonists are worth a few loads, and Terra gives more
// away for free. A builder makes more of them.
func stripTrips(p agent.Persona) int { return 1 + p.Build/3 }

// stripRoom is the fewest empty holds that make a colonist trip worth
// it (as WantColonize).
const stripRoom = 15

// stripTo is the planet an abandoned planet's colonists and products
// go to: the first of the rival's planets that is short of colonists,
// or its first planet, once its number is known; nil for none yet.
func stripTo(w *world.World, p agent.Persona) *world.Planet {
	if pl := ShortColonists(w, p); pl != nil {
		return pl
	}
	for _, pl := range w.Estate.Planets {
		if pl.Number > 0 {
			return pl
		}
	}
	return nil
}

// WantStrip is the abandoned planet to strip now, or nil: one with
// money in its treasury (taken out on any trip), or with colonists
// when the rival has a new planet for them and room aboard, within
// reach today.
func WantStrip(w *world.World, p agent.Persona) *world.Planet {
	if w.InPod() || w.Status.HoldsEmpty == nil {
		return nil
	}
	for _, pl := range w.Estate.Abandoned {
		if !pl.Strip || w.Unsafe(pl.Sector) || turnsTo(w, pl.Sector)*2+knobs.K.BankTurns > w.Turns() {
			continue
		}
		if pl.Citadel > 0 && pl.Treasury > 0 {
			return pl
		}
		if pl.Population() > 0 && *w.Status.HoldsEmpty >= stripRoom && stripTo(w, p) != nil {
			return pl
		}
	}
	return nil
}

// Strip takes what it can off an abandoned planet: the treasury, then
// colonists into the empty holds and products into what is left, and
// carries them to the rival's new planet.
type Strip struct {
	Planet *world.Planet
	took   bool // landed and took what it could
	left   bool // left the load on the new planet
	steps  int
}

func (*Strip) Name() string { return "strip" }

func (s *Strip) Step(ctx context.Context, r *agent.Rival) (agent.Status, error) {
	w, pl := r.W, s.Planet
	if s.steps++; s.steps > maxTripSteps {
		r.Logf("strip: gave up after %d steps in %d", s.steps-1, w.Here)
		return agent.Done, nil
	}
	if !slices.Contains(w.Estate.Abandoned, pl) {
		// Someone else's now: the plunder rules are for it.
		return agent.Done, s.away(ctx, r)
	}
	if !s.took {
		return s.take(ctx, r)
	}
	if s.left || colonistsAboard(w) == 0 {
		return agent.Done, s.away(ctx, r)
	}
	dest := stripTo(w, r.P)
	if dest == nil {
		return agent.Done, s.away(ctx, r)
	}
	if w.Landed() == pl {
		_, err := r.Do(ctx, "liftoff", nil)
		return agent.Running, err
	}
	if here, err := travel(ctx, r, dest.Sector); !here {
		if agent.NoRoute(err) || unsafe(err) {
			return agent.Done, nil
		}
		return agent.Running, err
	}
	if w.Landed() == nil {
		return agent.Running, landOn(ctx, r, dest)
	}
	s.left = true
	groups := map[string]any{}
	for g, k := range spread(w.Now(dest), colonistsAboard(w), colonistShare) {
		if k > 0 {
			groups[world.Products[g]] = k
		}
	}
	leave := map[string]any{"colonists": groups}
	for _, g := range world.Products {
		if w.Cargo(g) > 0 {
			leave[g] = "all"
		}
	}
	_, err := r.Do(ctx, "planet", map[string]any{"leave": leave})
	r.Logf("strip: left %v on %s from %s", leave, dest.Name, pl.Name)
	if unsafe(err) {
		err = nil
	}
	return agent.Running, err
}

// take lands on the abandoned planet and takes its treasury, its
// colonists and products as the holds allow.
func (s *Strip) take(ctx context.Context, r *agent.Rival) (agent.Status, error) {
	w, pl := r.W, s.Planet
	if here, err := travel(ctx, r, pl.Sector); !here {
		if agent.NoRoute(err) || unsafe(err) {
			r.Logf("strip: no way to %s in %d: %v", pl.Name, pl.Sector, err)
			return agent.Done, nil
		}
		return agent.Running, err
	}
	if w.Landed() != pl {
		_, err := r.Do(ctx, "land", map[string]any{"planet": pl.Number})
		var f *agent.Failed
		if errors.As(err, &f) && f.Done.Reason == events.ReasonBlocked && atEncounter(r) {
			// Its fighters stop it: someone else's now (found.go).
			r.Logf("strip: %s in %d is guarded against us: someone took it", pl.Name, pl.Sector)
			_, err = r.Do(ctx, "retreat", nil)
			return agent.Done, ignoreFailed(err)
		}
		if err != nil || w.Landed() != pl {
			return agent.Done, ignoreFailed(s.away(ctx, r))
		}
	}
	s.took = true
	if pl.Citadel > 0 && pl.Treasury > 0 {
		before := pl.Treasury
		if _, err := r.Do(ctx, "treasury", map[string]any{"withdraw": "all"}); err != nil && !unsafe(err) {
			return agent.Running, err
		}
		r.Logf("strip: took %d from %s's treasury", before-pl.Treasury, pl.Name)
	}
	take := map[string]any{}
	room := *w.Status.HoldsEmpty
	if dest := stripTo(w, r.P); dest != nil && room >= stripRoom {
		groups := map[string]any{}
		for _, g := range byMost(pl.Colonists) {
			if k := min(room, pl.Colonists[g]); k > 0 {
				groups[world.Products[g]] = k
				pl.Colonists[g] -= k
				room -= k
			}
		}
		if len(groups) > 0 {
			take["colonists"] = groups
			pl.Trips++
		}
		for g, name := range world.Products {
			if k := min(room, pl.Amount[g]); k > 0 {
				take[name] = k
				room -= k
			}
		}
	}
	if len(take) > 0 {
		_, err := r.Do(ctx, "planet", map[string]any{"take": take})
		r.Logf("strip: took %v off %s (trip %d)", take, pl.Name, pl.Trips)
		if err != nil && !unsafe(err) {
			return agent.Running, err
		}
	}
	// What is left stays once it is not worth another trip; colonists
	// with no new planet for them yet wait for one.
	pl.Strip = pl.Population() >= stripRoom && pl.Trips < stripTrips(r.P)
	_, err := r.Do(ctx, "liftoff", nil)
	return agent.Running, err
}

// away lifts off if it is still on a planet.
func (s *Strip) away(ctx context.Context, r *agent.Rival) error {
	if r.W.Landed() == nil && r.W.OnPrize() == nil {
		return nil
	}
	_, err := r.Do(ctx, "liftoff", nil)
	return err
}

// byMost is the production groups, the most colonists first.
func byMost(c [3]int) []int {
	g := []int{0, 1, 2}
	slices.SortStableFunc(g, func(a, b int) int { return c[b] - c[a] })
	return g
}

// revisitEvery is the days between a raider's looks at a planet it
// abandoned: a keen raider comes back sooner. The planet's sector
// spreads the days, so no two planets are looked at on one schedule.
func revisitEvery(p agent.Persona, pl *world.Planet) int {
	return 2 + (10-p.Raid)/2 + pl.Sector%3
}

// WantRevisit is the abandoned planet a raider goes back to look at
// today, or nil: one it hasn't looked at for revisitEvery days, in
// reach. Someone dumb enough to claim it and build it up has made it a
// prize (plunder.go).
func WantRevisit(w *world.World, p agent.Persona) *world.Planet {
	if !RaidsPlanets(p) {
		return nil
	}
	for _, pl := range w.Estate.Abandoned {
		last := pl.Visited
		if last == "" {
			last = pl.Left
		}
		if w.Age(last) < revisitEvery(p, pl) || w.Unsafe(pl.Sector) {
			continue
		}
		if t := turnsTo(w, pl.Sector); t > knobs.K.PlanetTurns || t+knobs.K.BankTurns > w.Turns() {
			continue
		}
		return pl
	}
	return nil
}

// Revisit is the raid on an abandoned planet: if it is still the
// rival's it lands and leaves; if someone claimed it, the raid goes on
// as for any planet (Plunder).
func Revisit(w *world.World, pl *world.Planet) *Plunder {
	pl.Visited = w.Date.Format("2006-01-02")
	return &Plunder{Prize: w.AbandonedPrize(pl)}
}
