package goals

import (
	"context"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/knobs"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
)

// A rival whose planet has a citadel of level 2 or more sleeps in it
// (the `remain` action, docs/events.md): the ship is in no sector, so
// nobody sees or attacks it, and it costs nothing. To reach it a raider
// must first destroy every fighter on the planet, land (under the
// quasar cannon from level 3) and evict it. At level 1 anyone may land
// and evict the sleeper, so there it parks or cloaks as before. It is
// preferred over both, but only when the planet is in reach of the
// day's turns; it wakes on the planet the next morning (brain/day.go
// lifts off first).

// bedLevel is the citadel level a rival sleeps in: from level 2 a
// lander must destroy the planet's fighters first.
const bedLevel = 2

// bedFrom is the lowest citadel the rival sleeps in: bedLevel, but
// level 1 for a builder racing for bases. Its planets spend days 5-15
// at level 1, and in mixed seasons it ran out of turns or parked in
// space those nights and pirates destroyed its ship (and the
// torpedoes' and products' money) days 7-11. Inside, no hunt in space
// finds it; only a lander who evicts it, which hunters do only to a
// contender (digout.go), and it is not one before its level 3s.
func bedFrom(w *world.World, p agent.Persona) int {
	if Racing(w, p) {
		return 1
	}
	return bedLevel
}

// Bed is the planet the rival sleeps in tonight, nil for none: a
// vaulting rival's (Vaults) nearest
// planet with a citadel of bedLevel or more, the trip there in reach
// of the turns left. Not when the night's bed failed today (NoBed).
func Bed(w *world.World, p agent.Persona) *world.Planet {
	if knobs.K.CitadelSleep <= 0 || !Vaults(w, p) || w.InPod() || w.Estate.NoBed {
		return nil
	}
	var bed *world.Planet
	best := 0
	// Hunted, the hardest planet to dig it out of: the best citadel
	// (a cannon from level 3, shields at 5), then the most fighters.
	// Otherwise a cannon's citadel (fortress.go) over a lesser one.
	// Then the nearest.
	hard := hunted(w, p)
	for _, pl := range w.Estate.Planets {
		now := w.Now(pl)
		if pl.Number == 0 || now.Citadel < bedFrom(w, p) || !sleepsOn(w, p, pl) {
			continue
		}
		t := turnsTo(w, pl.Sector)
		sc := -t
		if hard {
			sc += now.Citadel*1000 + min(now.Fighters, 20000)/100
		} else {
			sc += min(now.Citadel, cannonLevel) * 1000
		}
		if t <= w.Turns() && (bed == nil || sc > best) {
			bed, best = pl, sc
		}
	}
	return bed
}

// WantRemain says whether to head for the night's citadel now: there
// is one, and the turns are down to the trip there.
func WantRemain(r *agent.Rival) bool {
	w := r.W
	if w.Parked || w.Turns() < 0 {
		return false
	}
	bed := Bed(w, r.P)
	return bed != nil && w.Turns() <= turnsTo(w, bed.Sector)+knobs.K.BankTurns
}

// Night is the goal that ends a day early (trading ran out, a builder's
// rest): the citadel when there is one in reach, else parking when the
// rival is Wary, else nil.
func Night(r *agent.Rival) agent.Goal {
	switch {
	case r.W.Parked:
		return nil
	case Bed(r.W, r.P) != nil:
		return &Remain{}
	case Wary(r):
		return &Park{}
	}
	return nil
}

// Remain goes to the night's citadel, lands, settles the treasury as Stash
// would (credits aboard are taxed at login, sleeper or not) and
// sleeps there with ship trading off. The game exits. Anything going
// wrong marks the bed failed for today (NoBed), so the day ends as it
// would have without one.
type Remain struct {
	bed     *world.Planet
	lands   int
	stashed bool
	armed   bool
}

func (*Remain) Name() string { return "remain" }

func (g *Remain) Step(ctx context.Context, r *agent.Rival) (agent.Status, error) {
	w := r.W
	if g.bed == nil {
		if g.bed = Bed(w, r.P); g.bed == nil {
			return agent.Done, nil
		}
		r.Logf("remain: heading for the citadel on %s in %d (%d turns left)", g.bed.Name, g.bed.Sector, w.Turns())
	}
	if w.Ranks == nil && w.Landed() == nil && r.P.Caution() > 0 && w.Now(g.bed).Treasury >= int64(knobs.K.VaultThreatAt) {
		// Who might raid a fat treasury (world.KnownRaider): the
		// rankings show who is evil, for no turns, and tomorrow's
		// Fortify guards against it.
		_, err := r.Do(ctx, "rankings", nil)
		if w.Ranks == nil {
			w.Ranks = map[string]events.Ranked{} // read or not, once a day
		}
		if err := ignoreFailed(err); err != nil {
			return agent.Running, err
		}
	}
	if w.Landed() == nil {
		if here, err := travel(ctx, r, g.bed.Sector); !here {
			if agent.NoRoute(err) || unsafe(err) {
				return g.noBed(ctx, r, "no way there")
			}
			return agent.Running, err
		}
		if g.lands++; g.lands > 2 {
			return g.noBed(ctx, r, "could not land")
		}
		return agent.Running, landOn(ctx, r, g.bed)
	}
	if w.Landed() != g.bed {
		_, err := r.Do(ctx, "liftoff", nil) // on another of its planets
		return agent.Running, err
	}
	if w.Now(g.bed).Citadel < bedFrom(w, r.P) {
		// The display corrected the projection: the citadel is not
		// (or no longer) one to sleep in.
		return g.noBed(ctx, r, "citadel too low")
	}
	if !g.stashed {
		g.stashed = true
		if n := toStash(w, r.P); max(n, -n) >= int64(knobs.K.StashMin) {
			if err := settle(ctx, r, g.bed, "remain"); err != nil {
				return agent.Running, err
			}
		}
	}
	if !g.armed {
		// The cannon set before the night (fortress.go); the fighters
		// left below all defend (military reaction 0).
		g.armed = true
		if err := arm(ctx, r, g.bed); err != nil {
			return agent.Running, err
		}
	}
	if n := w.Fighters() * knobs.K.BedGuard / 100; n > 0 && bedGuard(w, r.P, g.bed) && w.Estate.BedFighters == 0 {
		if _, err := r.Do(ctx, "planet", map[string]any{"leave": map[string]any{"fighters": n}}); err != nil {
			r.Logf("remain: leaving %d fighters on %s: %v", n, g.bed.Name, err)
		} else {
			w.Estate.BedFighters = n
			r.Logf("remain: left %d fighters on %s for the night", n, g.bed.Name)
		}
	}
	d, err := r.Do(ctx, "remain", map[string]any{"trade": false})
	if err != nil || d == nil || !d.OK {
		r.Logf("remain: %v", err)
		return g.noBed(ctx, r, "the game refused")
	}
	w.Parked, w.Estate.Slept = true, true
	r.Logf("remain: sleeping in the citadel on %s in %d, %d credits aboard", g.bed.Name, g.bed.Sector, w.Credits())
	return agent.Done, nil
}

// noBed gives up tonight's citadel: lifts off if landed and lets the
// day end as before (Park, cloak).
func (g *Remain) noBed(ctx context.Context, r *agent.Rival, why string) (agent.Status, error) {
	r.W.Estate.NoBed = true
	r.Logf("remain: %s: not sleeping in a citadel tonight", why)
	if r.W.Landed() != nil {
		_, err := r.Do(ctx, "liftoff", nil)
		return agent.Done, err
	}
	return agent.Done, nil
}

// hasBed says whether the rival has a citadel it sleeps in, in reach or
// not: it buys no cloaks.
func hasBed(w *world.World, p agent.Persona) bool {
	if knobs.K.CitadelSleep <= 0 || !Vaults(w, p) {
		return false
	}
	for _, pl := range w.Estate.Planets {
		if pl.Number > 0 && w.Now(pl).Citadel >= bedLevel {
			return true
		}
	}
	return false
}

// bedGuard says whether the ship's fighters guard the planet it sleeps
// on overnight (BedGuard percent, taken back in the morning), where a
// digger must destroy them all to land and evict it, each worth about
// three of its own (PlanetLoss): when hunted, a contender every hunter
// sees in the rankings, or, from bedLevel, with any raider known
// (world.KnownRaider). Round 4: a merchant kept 1,299 aboard on a
// planet of 671; a pirate with 2,500 landed, evicted it and destroyed
// it, where 1,970 on the planet would have cost it about 6,000.
func bedGuard(w *world.World, p agent.Persona, pl *world.Planet) bool {
	if hunted(w, p) || exposed(w, p) {
		return true
	}
	if w.Now(pl).Citadel < bedLevel {
		return false
	}
	who, _ := w.KnownRaider()
	return who != ""
}
