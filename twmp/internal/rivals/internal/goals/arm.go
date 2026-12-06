package goals

import (
	"fmt"

	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/knobs"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
)

// Same-day arming. A hunter sizes its army to the best prey it has
// seen (war.go), but it learns of that prey on the hunt, carrying
// the army of yesterday's: a pirate met a thief's StarMaster with
// 2,500 fighters, judged it too strong, bought the 4,100 it needed
// after the hunt, and traded the rest of the day. By the next
// morning the thief had cloaked again, and in ten seasons the pirate
// never attacked it. So a hunter that finds a ship it could beat
// with the fighters its credits buy now goes to buy them (the shop
// errand, Shop) and comes back for it the same day (brain/raider.go).
//
// A ship seen today mostly stays where its trader quit until the
// next day; one whose trader is still playing moves on, the likelier
// the longer the trip. Boldness bounds the trip: knobs.K.ArmTrip
// turns at Boldness 10, less in proportion.

// armTrip is the turns a same-day arming trip for t takes, to the
// nearest class 0 port and on to t's sector, or why the hunter won't
// make it.
func armTrip(w *world.World, p agent.Persona, t world.Prey) (int, string) {
	lim := w.Status.ShipLimits
	want := needAll(w, t) + knobs.K.HuntKeep
	switch {
	case knobs.K.ArmTrip <= 0:
		return 0, "same-day arming is off"
	case t.Age > 0:
		return 0, "not seen today"
	case lim == nil || want > lim.Fighters:
		// A bigger ship is the next day's choice (ships.go): a
		// trade-in leaves the fighters with the old ship, and the
		// errands buy one when the quarry needs it.
		return 0, fmt.Sprintf("needs %d, the ship holds %d", want, maxFighters(w))
	}
	// What the shop errand would buy now, with the credits aboard: the
	// army war.go sizes to the quarry.
	if buy := Shopping(w, p)["fighters"]; w.Fighters()+buy < want {
		return 0, fmt.Sprintf("needs %d, can carry %d after shopping", want, w.Fighters()+buy)
	}
	shop, path, ok := w.Shop()
	if !ok {
		return 0, "no shop known"
	}
	back, ok := w.DistFrom(shop)[t.Sector]
	if !ok {
		return 0, "no way back from the shop"
	}
	trip := len(path) + back
	// The trip, the attacks and the day's last errands (the bank, a
	// parking spot) must fit in the turns left.
	most := min(knobs.K.ArmTrip*p.Boldness/10, w.Turns()-knobs.K.HuntRounds-knobs.K.BankTurns-knobs.K.ParkSlack)
	if trip > most {
		return 0, fmt.Sprintf("a %d-turn trip to the shop in %d and back, would go %d", trip, shop, max(most, 0))
	}
	return trip, ""
}

// ArmedFor says whether the hunter now carries enough to take the
// trader seen today by that name (and the guards in its sector).
func ArmedFor(w *world.World, name string) bool {
	for _, t := range w.Prey(0) {
		if t.Name == name {
			return w.Fighters()-knobs.K.HuntKeep >= needAll(w, t)
		}
	}
	return false
}

// ReturnHunt is the hunt after an arming trip: only for the trader
// the hunt h left to arm for, with the turns h had left, and at least
// enough to get back and fight.
func ReturnHunt(w *world.World, h *Hunt) *Hunt {
	turns := h.Left
	for _, t := range w.Prey(0) {
		if d, ok := w.Dist()[t.Sector]; ok && t.Name == h.ArmFor {
			turns = max(turns, d+2*knobs.K.HuntRounds)
		}
	}
	return &Hunt{Turns: turns, Only: h.ArmFor}
}

// needAll is the fighters to take against a ship where it was seen:
// the ship's defence (need) and its sector's guards, unless a photon
// puts them out of action.
func needAll(w *world.World, t world.Prey) int {
	n := need(w, t)
	if g, ok := w.Guards[t.Sector]; ok && !photonWorth(w, &t) {
		n += guardNeed(g.Count)
	}
	return n
}

func maxFighters(w *world.World) int {
	if lim := w.Status.ShipLimits; lim != nil {
		return lim.Fighters
	}
	return 0
}
