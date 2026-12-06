package goals

import (
	"context"
	"slices"

	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
)

// Surviving a hostile table. Robbed of its treasury, a round 3 merchant
// rebought freighters with what it had left, spent it on holds, and
// flew them with no shields and no fighters among offensive fighters
// and mines: seven ships in ten days, while rivals whose shields
// "absorb most of their attack" lived. A veteran hit like that buys
// shields before it trades again (Armour), keeps out of the sectors
// that hurt it (world/scars.go), and after losing two ships in three
// days trades only the safest pair, the nearest, without exploring or
// hopping to better pairs further off (pairs.go).

// HeedsScars says whether a persona keeps out of the sectors that hurt
// it: a hunter's hits come from fights it chose.
func HeedsScars(p agent.Persona) bool { return !p.Hunts() }

// armourWant is the shields to carry once hit: the persona's shield
// floor, as far as the ship holds.
func armourWant(w *world.World, p agent.Persona) int {
	lim := w.Status.ShipLimits
	if lim == nil {
		return 0
	}
	return min(lim.Shields, shieldFloor(p))
}

// armourBuy is the shields to buy now: what armourWant lacks, as far
// as the credits aboard go, keeping a load's worth for trading.
func armourBuy(w *world.World, p agent.Persona) int {
	if w.Status.Shields == nil {
		return 0
	}
	price := Price(w, "shields")
	budget := max(w.Credits()/2, w.Credits()-load(w))
	return min(armourWant(w, p)-*w.Status.Shields, int(budget/max(1, price+price/5)))
}

// WantArmour says whether to buy shields before trading on: something
// hurt the ship lately (world.Struck), it heeds that, and the shields
// it lacks and can pay for are worth a trip.
func WantArmour(w *world.World, p agent.Persona) bool {
	if w.InPod() || !w.HeedScars || !HeedsScars(p) || !w.Struck() {
		return false
	}
	if _, _, ok := w.Shop(); !ok {
		return false
	}
	return armourBuy(w, p) >= minArmour
}

// minArmour is the fewest shields worth the trip: a handful stop
// nothing.
const minArmour = 50

// Armour goes to the nearest class 0 port and buys shields
// (armourBuy).
type Armour struct{}

func (*Armour) Name() string { return "armour" }

func (*Armour) Step(ctx context.Context, r *agent.Rival) (agent.Status, error) {
	w := r.W
	shop, path, ok := w.Shop()
	if !ok || shop != w.Here && len(path)+2 > w.Turns() {
		return agent.Done, nil
	}
	if here, st, err := goShop(ctx, r, "armour", shop); !here {
		return st, err
	}
	n := armourBuy(w, r.P)
	if n < minArmour {
		return agent.Done, nil
	}
	_, err := acquire(ctx, r, "armour", map[string]int{"shields": n})
	return agent.Done, err
}

// openWayHome dares the kept-out sectors on the way to sector s, one of
// the rival's own planets, when they are the only way there
// (world.WayIn), and has the game's plotter stop avoiding them: the
// game can only clear its whole list, so the rest is avoided again.
// It says whether it opened a way.
func openWayHome(ctx context.Context, r *agent.Rival, s int) bool {
	w := r.W
	if !w.HasPlanetIn(s) {
		return false
	}
	way := w.WayIn(s)
	if len(way) == 0 {
		return false
	}
	r.Logf("travel: the only way to our planet in %d crosses %v: daring it", s, way)
	listed := false
	for _, n := range way {
		w.Dare(n)
		listed = listed || w.Avoids[n]
	}
	if !listed {
		return true
	}
	keep := w.AvoidList()
	if _, err := r.Do(ctx, "avoid", map[string]any{"clear": true}); err != nil {
		r.Logf("avoid clear: %v", err)
		return false
	}
	for _, n := range keep {
		if !slices.Contains(way, n) {
			if _, err := r.Do(ctx, "avoid", map[string]any{"sector": n}); err != nil {
				r.Logf("avoid %d: %v", n, err)
			}
		}
	}
	return true
}
