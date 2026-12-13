package goals

import (
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/world"
)

// Facts the Strategist weighs at login (brain/strategist.go), here
// because they share the goals' own judgement of ships and pairs.

// UpgradeCost is the wealth the next better ship takes (shipCash, less
// the trade-in expected),
// the cheapest upgrade the Shipyards errand would buy once the money is
// there, if the rival can't afford one yet; 0 when NextShip finds one
// today, or there is none, or the catalogue is unread. It judges ships
// as NextShip does (worth, upgrade), so the two never disagree.
func UpgradeCost(w *world.World, p agent.Persona) int64 {
	if len(w.Ships) == 0 || w.NoShipyards {
		return 0
	}
	if _, ok := NextShip(w, p); ok {
		return 0 // the Shipyards errand will buy it today
	}
	cur, reserve := flown(w, p)
	cheapest := int64(0)
	for _, n := range sortedShips(w) {
		s := w.Ships[n]
		if !upgrade(w, p, s, cur) {
			continue
		}
		// One in reach that NextShip passed over waits on more than
		// money (the ISS stage's treasuries): nothing to save for.
		if c := shipCash(w, s, reserve) - TradeIn(w); c > w.Wealth() && (cheapest == 0 || c < cheapest) {
			cheapest = c
		}
	}
	return cheapest
}

// GoodPairs is how many known pairs, not resting, have the goods for a
// fair load (a third of the holds). Credits aboard don't count: a rival
// that banked last night draws on the bank, so a pair isn't less good
// at login for it.
func GoodPairs(w *world.World) int {
	n := 0
	for _, p := range usable(w) {
		if _, units, _ := trip(w, p); units >= max(1, w.Holds()/3) {
			n++
		}
	}
	return n
}
