package goals

import (
	"context"

	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/knobs"
	"github.com/mrdon/twvault/twmp/internal/rivals/world"
)

// knobs.K.ShieldFloor is the shields a ship always carries if it can.

// knobs.K.MinBuy is the fewest of an item worth a trip to a shop.

// knobs.K.GearShare is the share of spare credits spent on fighters and
// shields, once the holds are full: the rest stays as savings.

// podHoldPrice is about what an escape pod's hold costs at a class 0 port
// (four for 924, measured on TW Kelvin), padded a little.
const podHoldPrice = 300

// Shopping is what the rival should buy now at a class 0 port, by
// item: holds first, as many as its credits cover above the goods to
// fill them (load: holds pay best, so it spends down to that, below the
// float working keeps); once the ship carries all it can, fighters
// and shields with part of what is left. Empty: nothing worth a trip.
// The persona leans the shield floor, the share spent on gear and its
// split between fighters and shields (persona.go).
func Shopping(w *world.World, p agent.Persona) map[string]int {
	holds := w.Holds()
	if holds == 0 || w.Status.Credits == nil || w.Status.ShipLimits == nil {
		return nil
	}
	lim := w.Status.ShipLimits
	spare := w.Credits() - load(w)
	// Racing for bases, the torpedoes still to buy and the products the
	// planets wait on come before holds past knobs.K.BaseHolds, and
	// before gear: the last planet's first level sets the day of the
	// win (race.go).
	free, held := spare, raceNeed(w, p)+raceFloat(w, p)
	if held > 0 {
		spare = min(spare, w.Wealth()+w.Treasuries()-load(w)-held)
	}
	price := func(item string) int64 {
		p := Price(w, item)
		return p + p/5 // the next ones may cost more
	}
	out := map[string]int{}
	// Under threat a careful rival buys its defence on the same trip as
	// holds, not after: a new ship comes with room for holds and no
	// fighters, and a day's shop trips can all go on holds, leaving it
	// to park unguarded with everything aboard.
	defend := DefenceFighters(w, p, lim.Fighters) > 0
	if room := lim.Holds - holds; room > 0 {
		// The last few holds are worth a trip too, and in an escape pod
		// (room for 4, a few hundred credits each) every one: a pod's
		// income is its holds, and it must earn a ship.
		need := min(knobs.K.MinBuy, room)
		if w.InPod() {
			need = 1
		}
		// Each new hold needs goods to fill it too: a rival that spends
		// its last credits on holds can't buy a load, and drops every
		// pair it tries for the rest of the day.
		each := price("holds") + 60
		if w.InPod() {
			// A pod's holds cost a fraction of a ship's, but the price
			// remembered is the lost ship's: Careful Carl, podded with
			// 1,813 credits, read a hold at 1,401 (it was 231), bought
			// fighters instead, and kept one hold all day.
			each = min(each, podHoldPrice+podHoldPrice/5+60)
		}
		n := int(min(int64(room), spare/each))
		if held > 0 && holds < knobs.K.BaseHolds {
			// A racing builder's first holds come before the race's
			// money: each colonist trip and haul is a hold's worth, and
			// a baron left at the Mule's 40 holds started its planets'
			// first levels a day or two later.
			n = max(n, int(min(int64(min(room, knobs.K.BaseHolds-holds)), free/each)))
		}
		if n >= need {
			out["holds"] = n
			spare -= int64(n) * each
		}
		if !defend || w.InPod() {
			// Holds before anything else; in a pod even under threat:
			// a pod's income is its holds, and it must earn a ship.
			return out
		}
	}
	// Under threat, a careful rival carries fighters against it even
	// while saving: the credits aboard are what a hunter takes. Not
	// with a new ship in reach: they would go with the old one. They
	// come before the shield floor: parked, the fighters are the
	// guards, and a hunter judging a ship counts its class's most
	// shields whatever it carries.
	// Late in the day they come all the same: the ship is bought
	// tomorrow, if at all, and tonight the ship parks (a raider saving
	// for its next ship slept with 0 fighters and 70,000 aboard).
	late := w.Turns() >= 0 && w.Turns() <= knobs.K.GuardLate
	if _, ship := NextShip(w, p); (!ship || late) && w.Status.Fighters != nil {
		f := w.Status.Fighters
		want := DefenceFighters(w, p, lim.Fighters) - *f
		if n := int(min(int64(want), spare/price("fighters"))); n >= knobs.K.MinBuy {
			out["fighters"] = n
			spare -= int64(n) * price("fighters")
		}
	}
	// Shields soak up mines and Ferrengi fire before the hull: a few are
	// bought even while saving, as an unshielded ship can die to three
	// mines in a sector it wanders into.
	if sh := w.Status.Shields; sh != nil {
		want := min(lim.Shields, shieldFloor(p)) - *sh
		if richFighters(w, p) > 0 {
			want = lim.Shields - *sh // the army's first line: shields absorb first
		}
		if n := int(min(int64(want), spare/price("shields"))); n >= knobs.K.MinBuy {
			out["shields"] = n
			spare -= int64(n) * price("shields")
		}
	}
	if out["holds"] > 0 || lim.Holds > holds {
		return out // holds and defence before other gear
	}
	if w.StarDock() != 0 && BankRoom(w) > 0 && !BestShip(w, p) {
		return out // save (in the bank, untaxed) for a better ship first
	}
	if Warlord(w, p) {
		return realmShopping(w, p, out, spare, price) // realm.go
	}
	if p.Hunts() {
		return arming(w, p, out, spare, price)
	}
	if ExpRace(w, p) && !hunted(w, p) {
		// Its money is experience (veteran.go): credits drawn for a
		// day's busts bought 5,000 fighters and 1,000 shields with
		// the rest, about 1.1M (2,000 experience) of every solo
		// season, in a race lost by 1,000.
		return out
	}
	budget := spare * int64(gearSpend(p)) / 100
	fs, ss := gearSplit(p)
	maxF := lim.Fighters
	if army := armySize(p); army > 0 && hunted(w, p) {
		// A hunted rival's army is sized against a hunter (cloak.go),
		// rich or not today (buying it can take it under the line);
		// past it, fighters bought at ~200 earn nothing, and a
		// StarMaster would sink a million into filling its 5,000.
		maxF = min(maxF, army)
	}
	maxS := lim.Shields
	if starShipStage(p) {
		// A builder's money is for its planets: the ISS takes 30,000
		// fighters and 2,000 shields, and filling them from a fat
		// purse cost 600,000 (worth half that) on the day it was
		// bought.
		maxF, maxS = min(maxF, knobs.K.BuilderGear), min(maxS, knobs.K.BuilderGear)
	}
	for _, g := range []struct {
		item  string
		have  *int
		max   int
		share int
	}{{"fighters", w.Status.Fighters, maxF, fs}, {"shields", w.Status.Shields, maxS, ss}} {
		if g.have == nil || g.max <= *g.have {
			continue
		}
		n := int(min(int64(g.max-*g.have), budget*int64(g.share)/int64(fs+ss)/price(g.item))) + out[g.item]
		if n >= knobs.K.MinBuy {
			out[g.item] = min(n, g.max-*g.have)
		}
	}
	return out
}

// WantGuardShop says whether a trip to a shop for defence fighters is
// worth it past the day's shop trips: the rival wants fighters against
// a threat or a hostile table (DefenceFighters) and can now buy at
// least half of what it lacks or minGuards, knobs.K.MinBuy at the
// least: a merchant that could buy 145 of the 400 it lacked bought
// none and parked with 0. Rivals in a
// 7-day game bought 10-18 fighters on the morning's trips with 40,000
// aboard and parked that night with 0 and 300,000.
func WantGuardShop(w *world.World, p agent.Persona) bool {
	if w.Status.Fighters == nil || w.Status.ShipLimits == nil {
		return false
	}
	lack := DefenceFighters(w, p, w.Status.ShipLimits.Fighters) - *w.Status.Fighters
	if lack < knobs.K.MinBuy {
		return false
	}
	return Shopping(w, p)["fighters"] >= max(knobs.K.MinBuy, min(lack/2, minGuards))
}

// Shop goes to the nearest class 0 port and buys what Shopping says.
type Shop struct{}

func (*Shop) Name() string { return "shop" }

func (*Shop) Step(ctx context.Context, r *agent.Rival) (agent.Status, error) {
	w := r.W
	shop, path, ok := w.Shop()
	if !ok || shop != w.Here && len(path)+2 > w.Turns() {
		return agent.Done, nil // none known, or not worth the turns left today
	}
	if here, st, err := goShop(ctx, r, "shop", shop); !here {
		return st, err
	}
	want := Shopping(w, r.P)
	if len(want) == 0 {
		return agent.Done, nil
	}
	_, err := acquire(ctx, r, "shop", want)
	return agent.Done, err
}
