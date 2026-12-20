package goals

import (
	"context"

	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/world"
)

// A citadel level takes products on the planet, which its colonists
// make slowly (a level 1 citadel's 250 equipment is two weeks of
// 275,000 equipment colonists). Ports sell them for a few tens of
// credits a unit, so a builder buys what is short and carries it home:
// money for days.

// Shortage is the planet whose next citadel level lacks a product, the
// product and how many; nil when nothing is short or colonists are
// what it waits for (products bought before they are would sit idle).
func Shortage(w *world.World, pr agent.Persona) (*world.Planet, string, int) {
	if w.HasDrive() {
		// The capital keeps fuel ore for the jumps (refuel).
		for _, p := range w.Estate.Planets {
			if n := w.Now(p); p.Number > 0 && n.Amount[0] < jumpStock {
				return p, "fuel_ore", jumpStock - n.Amount[0]
			}
		}
	}
	for _, p := range buildOrder(w) {
		n := w.Now(p)
		lv := nextLevel(n)
		need, ok := citadelNeed[lv]
		if !ok || lv > topLevel(w, pr) || p.Number == 0 || n.Population()*10 < need[0]*7 || !inTime(w, n, lv) {
			continue
		}
		// The product shortest after the planet's own making until it
		// can start the level (a day, or the build under way): seasons
		// hauled fuel ore first, which the planet makes fastest, while
		// equipment held the citadel up for days.
		days := max(1, n.BuildDays)
		if n.BuildDays == 0 && Racing(w, pr) {
			// Racing, a planet with no level under way starts its next
			// the day the products are there: seasons waited a day for
			// the planet to make the last 7 equipment itself.
			days = 0
		}
		best, most := -1, 0
		for g := range world.Products {
			if short := need[g+1] - n.Amount[g] - n.Daily[g]*days; short > most {
				best, most = g, short
			}
		}
		if best >= 0 {
			return p, world.Products[best], most
		}
	}
	return nil, "", 0
}

// jumpStock is the fuel ore a builder with the drive keeps on each
// planet for its jumps: a day of colonist trips at 3 a hop.
const jumpStock = 300

// Waiting says whether the estate only waits: a citadel level under
// construction, and no colonists or products wanted.
func Waiting(w *world.World, p agent.Persona) bool {
	if WantColonize(w, p) != nil || WantHaul(w, p) {
		return false
	}
	for _, p := range w.Estate.Planets {
		if w.Now(p).BuildDays > 0 {
			return true
		}
	}
	return false
}

// WantHaul says whether a haul pays now: something is short, a port
// known to sell it is reachable, and the holds are mostly empty.
func WantHaul(w *world.World, pr agent.Persona) bool {
	p, prod, _ := Shortage(w, pr)
	if p == nil || w.InPod() || w.Status.HoldsEmpty == nil || *w.Status.HoldsEmpty < 20 || haulable(w, pr, prod) < haulMin {
		return false
	}
	return w.Path(func(s int) bool { return stocked(w, s, prod) }) != nil || stocked(w, w.Here, prod)
}

// stocked says whether the port at s sells the product and is believed
// to have some left: seasons emptied the nearest port of equipment and
// went back to it 24 times in a day for nothing.
func stocked(w *world.World, s int, prod string) bool {
	return w.Sells(s, prod) && w.Stock(s, prod).Amount >= haulMin
}

// haulable is the most units of a product the credits aboard pay for
// above a floor, a load's working capital (and what of a racing
// builder's ship float the bank doesn't hold, floatAboard): seasons
// left a racing baron with 1 credit after its hauls, and its day's
// trading with nothing to buy. Money in the
// bank buys nothing at a port: counted, a baron with its 100,000
// banked went to the port 21 times in a day and bought nothing (a
// racing builder draws it first: WantRaceDraw).
func haulable(w *world.World, p agent.Persona, prod string) int {
	return int(max(0, w.Credits()-load(w)-floatAboard(w, p)) / int64(world.UnitCost(prod, 0)))
}

// haulMin is the fewest units worth a haul's trip to a port.
const haulMin = 10

// Haul buys the short product at the nearest port that sells it and
// leaves it on the planet.
type Haul struct {
	steps  int
	planet *world.Planet
	prod   string
	bought bool
	left   bool
}

func (*Haul) Name() string { return "haul" }

func (h *Haul) Step(ctx context.Context, r *agent.Rival) (agent.Status, error) {
	w := r.W
	if h.steps++; h.steps > maxTripSteps {
		r.Logf("haul: gave up after %d steps in %d", h.steps-1, w.Here)
		return agent.Done, nil
	}
	if h.left {
		if w.Landed() != nil {
			_, err := r.Do(ctx, "liftoff", nil)
			return agent.Done, err
		}
		return agent.Done, nil
	}
	if !h.bought {
		p, prod, short := Shortage(w, r.P)
		if p == nil {
			return agent.Done, nil
		}
		h.planet, h.prod = p, prod
		if !stocked(w, w.Here, prod) {
			path := w.Path(func(s int) bool { return stocked(w, s, prod) })
			if path == nil {
				return agent.Done, nil
			}
			_, err := r.Do(ctx, "move", map[string]any{"sector": path[len(path)-1]})
			if agent.NoRoute(err) || unsafe(err) {
				return agent.Done, nil
			}
			return agent.Running, err
		}
		h.bought = true
		n := min(short, *w.Status.HoldsEmpty, haulable(w, r.P, prod))
		if n <= 0 {
			return agent.Done, nil
		}
		d, err := r.Do(ctx, "trade", map[string]any{"buy": map[string]any{prod: n}})
		if d != nil {
			r.Logf("haul: %s for %s: %s", prod, p.Name, tradesText(d.Trades))
		}
		if err = ignoreFailed(err); err != nil || w.Cargo(prod) == 0 {
			return agent.Done, err
		}
		return agent.Running, nil
	}
	if here, err := travel(ctx, r, h.planet.Sector); !here {
		if agent.NoRoute(err) || unsafe(err) {
			return agent.Done, nil
		}
		return agent.Running, err
	}
	if w.Landed() == nil {
		return agent.Running, landOn(ctx, r, h.planet)
	}
	h.left = true
	_, err := r.Do(ctx, "planet", map[string]any{"leave": map[string]any{h.prod: "all"}})
	if unsafe(err) {
		err = nil
	}
	if err == nil && h.prod == "fuel_ore" {
		err = arm(ctx, r, h.planet) // the sector level follows the fuel ore
	}
	return agent.Running, err
}

// Rest is the end of a short day (World.Estate.Resting): nothing to do.
type Rest struct{}

func (*Rest) Name() string { return "rest" }

func (*Rest) Step(context.Context, *agent.Rival) (agent.Status, error) { return agent.Done, nil }
