package goals

import (
	"context"
	"slices"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/knobs"
	"github.com/mrdon/twvault/twmp/internal/rivals/world"
)

// terra is Sol's sector, where Terra gives colonists away.
const terra = 1

// colonistShare is how a planet's colonists are spread over fuel ore,
// organics and equipment, in percent: a level 2 citadel takes 500 fuel
// ore, 250 organics and 500 equipment in all, and a thousand colonists
// make 1/3, 1/7 and 1/13 of a unit a day of each, so equipment gets the
// most hands and the three come out about together.
var colonistShare = [3]int{20, 25, 55}

// marketShare is the spread in the ISS stage, when the planets work
// for market: a thousand colonists make a day about 17 credits of fuel
// ore (1/3 a unit at ~50 a unit, as sold in the seasons), 10 of
// organics (1/7 at ~70) and 8 of equipment (1/13 at ~110), so fuel ore
// gets the most hands, and the jumps burn it too.
var marketShare = [3]int{45, 35, 20}

// fortressShare is the spread on a planet with a quasar cannon
// (fortress.go) and no drive: its fuel ore is the cannon's shot, and a
// thousand colonists make the most of it a day (1/3 a unit).
var fortressShare = [3]int{50, 15, 35}

// perUnit is the colonists (thousands) that make a unit of each product
// a day on a class M planet (measured: 1/3, 1/7, 1/13).
var perUnit = [3]int{3, 7, 13}

// crowded says whether a production group has outgrown the planet: in
// the seasons a class M planet's 1,619k equipment colonists made 29 a
// day (a quarter of their 1/13), 2,000k made none, and the game took
// no more. Under 70% of the rate, the group gets no more hands.
func crowded(p world.Planet, g int) bool {
	c := p.Colonists[g]
	return c >= 300 && p.Daily[g]*perUnit[g]*10 < c*7
}

// roomy says whether a planet has a production group to grow.
func roomy(p world.Planet) bool {
	return !crowded(p, 0) || !crowded(p, 1) || !crowded(p, 2)
}

// WantColonize is the planet to take colonists to, or nil: the first of
// the rival's planets short of its colonistGoal (buildOrder), once its
// number is known. A ship with few empty holds isn't worth the trip.
func WantColonize(w *world.World, pr agent.Persona) *world.Planet {
	if w.InPod() || w.Status.HoldsEmpty == nil {
		return nil
	}
	if w.TerraEmpty && colonistsAboard(w) == 0 {
		return nil
	}
	room := *w.Status.HoldsEmpty + colonistsAboard(w)
	if Racing(w, pr) {
		// The trip leaves a trade load on the planet first (dump), as
		// its citadel's products: trading asks for errands only at the
		// far port, with the load back bought, and on a pair that
		// carries both ways a racing baron's planets got no trip all
		// day.
		room += cargo(w)
	}
	if room < 15 {
		return nil
	}
	if p := ShortColonists(w, pr); p != nil {
		return p
	}
	// Colonists aboard with every planet crowded go to the capital all
	// the same (spread), not stay in the holds.
	if colonistsAboard(w) > 0 && len(w.Estate.Planets) > 0 && w.Estate.Planets[0].Number > 0 {
		return w.Estate.Planets[0]
	}
	return nil
}

// TerraContested says whether Terra ran dry on the rival lately
// (knobs.TerraEarly days): the day's colonist trips then go first,
// before the other traders take Terra's colonists (brain/merchant.go).
func TerraContested(w *world.World) bool {
	return w.TerraDryDays(knobs.K.TerraEarly) > 0
}

// TerraScarce says whether Terra ran dry on most recent days
// (knobs.TerraScarce of the last 5): the rival then makes
// knobs.TerraScarceTrips colonist trips a day at most, and a planet
// short of colonists is no reason for a build day.
func TerraScarce(w *world.World) bool {
	return knobs.K.TerraScarce > 0 && w.TerraDryDays(5) >= knobs.K.TerraScarce
}

// ShortColonists is the first of the rival's planets short of its
// colonistGoal (buildOrder), whatever the ship carries now: the day's
// focus is chosen at login, often with a load aboard.
func ShortColonists(w *world.World, pr agent.Persona) *world.Planet {
	for _, p := range buildOrder(w) {
		if n := w.Now(p); p.Number > 0 && n.Population() < colonistGoal(w, pr, n) && roomy(n) {
			return p
		}
	}
	return nil
}

// buildOrder is the rival's planets in the order their wants are met:
// those with no citadel level under way first, as colonists or products
// there start a level the day they arrive, while a planet building one
// needs them only when it is done (four days or more). In the order
// made within each.
func buildOrder(w *world.World) []*world.Planet {
	var idle, busy []*world.Planet
	for _, p := range w.Estate.Planets {
		if w.Now(p).BuildDays > 0 {
			busy = append(busy, p)
		} else {
			idle = append(idle, p)
		}
	}
	if w.Ambition == string(agent.PlanetBases) {
		// Racing for bases, the planet furthest behind comes first:
		// the last planet's citadel sets the day of the win, and the
		// first has days to spare.
		slices.SortStableFunc(idle, func(a, b *world.Planet) int { return w.Now(a).Citadel - w.Now(b).Citadel })
	}
	return append(idle, busy...)
}

func colonistsAboard(w *world.World) int {
	if w.Status.Colonists == nil {
		return 0
	}
	return *w.Status.Colonists
}

// Colonize is a trip: colonists from Terra, left on the planet by
// production group.
type Colonize struct {
	Planet *world.Planet
	left   bool
	steps  int
	dumped bool // the trade goods aboard left on the planet first
}

func (*Colonize) Name() string { return "colonize" }

func (c *Colonize) Step(ctx context.Context, r *agent.Rival) (agent.Status, error) {
	w, p := r.W, c.Planet
	if c.steps++; c.steps > maxTripSteps {
		// A trip is a dozen steps; a move that keeps stopping short
		// (interruptions don't count as failures) must not eat the day.
		r.Logf("colonize: gave up after %d steps in %d", c.steps-1, w.Here)
		return agent.Done, nil
	}
	if c.left {
		if w.Landed() != nil {
			_, err := r.Do(ctx, "liftoff", nil)
			return agent.Done, err
		}
		return agent.Done, nil
	}
	if colonistsAboard(w) == 0 && !c.dumped && laden(w) {
		return c.dump(ctx, r)
	}
	if colonistsAboard(w) == 0 {
		if here, err := travel(ctx, r, terra); !here {
			return c.stuck(r, err)
		}
		if _, err := r.Do(ctx, "land", nil); err != nil {
			return agent.Done, err
		}
		room := 0
		if w.Status.HoldsEmpty != nil {
			room = *w.Status.HoldsEmpty
		}
		d, err := r.Do(ctx, "planet", map[string]any{"take": map[string]any{"colonists": "max"}})
		if unsafe(err) || err == nil && (d == nil || len(d.Moved) == 0) {
			// Terra is drained: the rivals and players before took its
			// colonists, which come back overnight. Not a failure, but
			// no trip until tomorrow (a retry lands for nothing again).
			w.TerraRanDry()
			r.Logf("colonize: Terra has no colonists today: %v", err)
			return agent.Done, nil
		}
		if err != nil {
			r.Logf("colonize: no colonists: %v", err)
			return agent.Done, err
		}
		if took := d.Moved[0].Count; took < room {
			// Fewer than the holds take: these were Terra's last.
			w.TerraRanDry()
			r.Logf("colonize: Terra's last %d colonists", took)
		}
		return agent.Running, nil
	}
	if here, err := travel(ctx, r, p.Sector); !here {
		return c.stuck(r, err)
	}
	if w.Landed() == nil {
		return agent.Running, landOn(ctx, r, p)
	}
	n := colonistsAboard(w)
	share := colonistShare
	switch {
	case w.HasDrive():
		share = marketShare
	case fortified(w, p):
		share = fortressShare
	}
	split := spread(w.Now(p), n, share)
	if split == [3]int{} { // nothing aboard to leave
		r.Logf("colonize: %s is full", p.Name)
		return agent.Running, liftoff(ctx, r, &c.left)
	}
	groups := map[string]any{}
	for g, k := range split {
		if k > 0 {
			groups[world.Products[g]] = k
		}
	}
	c.left = true
	d, err := r.Do(ctx, "planet", map[string]any{"leave": map[string]any{"colonists": groups}})
	if d != nil {
		moved := 0
		for _, m := range d.Moved {
			if m.Product == "colonists" && m.Side == "leave" {
				moved += m.Count
			}
		}
		r.Logf("colonize: %d colonists to %s: %v (had %d), %d moved", n, p.Name, split, w.Now(p).Population()-n, moved)
	}
	if unsafe(err) {
		err = nil
	}
	if err == nil {
		err = refuel(ctx, r, p) // for the next trip's jumps
	}
	return agent.Running, err
}

// laden says whether trade goods fill half the holds or more: the
// trip is called after a sale at the far port, often with the return
// load just bought, and seasons carried 15 colonists a trip beside it.
func laden(w *world.World) bool {
	return w.Status.HoldsEmpty != nil && *w.Status.HoldsEmpty*2 < w.Holds() && cargo(w) > 0
}

func cargo(w *world.World) int {
	n := 0
	for _, p := range world.Products {
		n += w.Cargo(p)
	}
	return n
}

// dump takes the trade goods aboard to the planet first and leaves
// them there: they are what its citadel is built from (a haul), and
// the holds are then free for a full load of colonists.
func (c *Colonize) dump(ctx context.Context, r *agent.Rival) (agent.Status, error) {
	w, p := r.W, c.Planet
	if here, err := travel(ctx, r, p.Sector); !here {
		return c.stuck(r, err)
	}
	if w.Landed() == nil {
		return agent.Running, landOn(ctx, r, p)
	}
	c.dumped = true
	goods := map[string]any{}
	for _, g := range world.Products {
		if w.Cargo(g) > 0 {
			goods[g] = "all"
		}
	}
	_, err := r.Do(ctx, "planet", map[string]any{"leave": goods})
	r.Logf("colonize: left the cargo on %s first: %v", p.Name, goods)
	if unsafe(err) {
		err = nil
	}
	if err != nil {
		return agent.Running, err
	}
	_, err = r.Do(ctx, "liftoff", nil)
	return agent.Running, err
}

// stuck ends the trip when the way is shut.
func (c *Colonize) stuck(r *agent.Rival, err error) (agent.Status, error) {
	if agent.NoRoute(err) || unsafe(err) {
		r.Logf("colonize: %v", err)
		return agent.Done, nil
	}
	return agent.Running, err
}

// spread splits n colonists over the groups toward share of the
// planet's population after they land, leaving out crowded groups; the
// rest go to the first group with room. All zero: no room anywhere.
func spread(p world.Planet, n int, share [3]int) [3]int {
	total := p.Population() + n
	var out [3]int
	left := n
	for g := range out {
		if crowded(p, g) {
			continue
		}
		want := max(0, total*share[g]/100-p.Colonists[g])
		out[g] = min(want, left)
		left -= out[g]
	}
	for _, g := range []int{2, 0, 1} {
		if left > 0 && !crowded(p, g) {
			out[g] += left
			left = 0
		}
	}
	if left == n && n > 0 {
		// Every group is crowded, but these are aboard: colonists in the
		// holds would block trading for good. The smallest group takes
		// them (the game refuses only far past crowded: 2,000k).
		g := 0
		for i := range p.Colonists {
			if p.Colonists[i] < p.Colonists[g] {
				g = i
			}
		}
		out[g] = n
	}
	return out
}

// liftoff marks a trip's planet work done and leaves the planet.
func liftoff(ctx context.Context, r *agent.Rival, done *bool) error {
	*done = true
	_, err := r.Do(ctx, "liftoff", nil)
	return err
}

// maxTripSteps bounds an estate trip's steps.
const maxTripSteps = 40

// builderHolds is the most holds a builder credits a ship with: it
// carries colonists, a hold each, as well as goods.
const builderHolds = 150

// builderScore is a builder's ship score: holds count further, so the
// Imperial StarShip (150 holds, 208 moves) beats the Merchant Freighter
// (60, 375) once it may buy one; the Colonial Transport's 250 holds
// don't make up for its 146 moves.
//
// The Taurean Mule (150 holds, 208 moves) scores the same as the ISS on
// that count, so a builder kept its Mule for good; but the ISS's
// TransWarp drive makes a planet's errands a turn a jump, so in the ISS
// stage it counts half again.
func builderScore(s events.ShipSpec) int {
	n := min(s.MaxHolds, builderHolds) * s.MovesPerDay
	if s.TransWarp && knobs.K.StarShipStage > 0 {
		n += n / 2
	}
	return n
}
