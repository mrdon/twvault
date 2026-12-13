package goals

import (
	"github.com/mrdon/twvault/twmp/internal/rivals/world"
)

// The Shipyards' trade-in offer in 1.03d is the ship's hull, drive and
// computer at the catalogue's costs times its condition (90% new, 53%
// the most worn seen), plus its holds, fighters, shields and gear. The
// offer shows only inside the Shipyards' Buy, so a rival judges what
// it can buy by the least it expects (TradeIn) and lets the game's "You
// can not afford it!" correct it (Shipyard).
//
// An escape pod's offer, measured on TW Kelvin with Careful Carl
// podded and 25 credits aboard, was 14,202: 3,600 each for the hull,
// drive and computer, 180 for its hold, 162 for its fighter, 2,160 for
// 30 shields and 900 for the density scanner. That buys a Scout
// Marauder (13,200) at once; counting none of it, Carl stayed in the
// pod for days, saving 15,200 in cash at a pod's few credits a turn.
const (
	podParts   = 3 * 3600
	podHold    = 180
	podFighter = 162
	podShield  = 72
	podScanner = 900
)

// TradeIn is the least the Shipyards should offer for the ship flown:
// a pod's measured parts and gear, or half the catalogue cost of
// another ship's hull, drive and computer (below the most worn ship
// seen); 0 for a ship not in the catalogue.
func TradeIn(w *world.World) int64 {
	if w.InPod() {
		v := int64(podParts + podHold*w.Holds())
		if f := w.Status.Fighters; f != nil {
			v += int64(podFighter * *f)
		}
		if s := w.Status.Shields; s != nil {
			v += int64(podShield * *s)
		}
		if g := w.Status.Gear; g != nil && g.Scanner != "" {
			v += podScanner
		}
		return v
	}
	s, ok := CurrentShip(w)
	if !ok {
		return 0
	}
	return int64(s.HullCost+s.DriveCost+s.ComputerCost) / 2
}

// purse is what a ship purchase can draw on: credits aboard, the bank,
// and the trade-in.
func purse(w *world.World) int64 { return w.Wealth() + TradeIn(w) }
