package goals

import (
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/knobs"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
)

// Facts the Strategist weighs at login (brain/strategist.go), here
// because they share the goals' own judgement of ships and pairs.

// UpgradeCost is what the next better ship costs, the cheapest that
// would be an upgrade, if the rival can't afford it yet; 0 when it can,
// or there is none, or the catalogue is unread.
func UpgradeCost(w *world.World) int64 {
	if len(w.Ships) == 0 || w.NoShipyards {
		return 0
	}
	cur := 0
	reserve := knobs.K.PodReserve
	if s, ok := CurrentShip(w); ok {
		cur, reserve = score(s), knobs.K.UpgradeReserve
	}
	cheapest := int64(0)
	for _, n := range sortedShips(w) {
		s := w.Ships[n]
		if s.Class == "" || score(s)*10 <= cur*knobs.K.UpgradeGain {
			continue
		}
		c := int64(s.Cost + reserve)
		if c <= w.Wealth() {
			return 0 // the Shipyards errand will buy it today
		}
		if cheapest == 0 || c < cheapest {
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
