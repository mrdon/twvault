package goals

import (
	"context"
	"errors"
	"fmt"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/knobs"
	"slices"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
)

// guessPrice is what one of each item is taken to cost before the rival
// has bought any; the last price paid is used after that. Holds get
// dearer the more a ship has, so their guess is padded.
var guessPrice = map[string]int{"holds": 700, "fighters": 200, "shields": 200}

// knobs.K.ShieldFloor is the shields a ship always carries if it can.

// knobs.K.MinBuy is the fewest of an item worth a trip to a shop.

// knobs.K.GearShare is the share of spare credits spent on fighters and
// shields, once the holds are full: the rest stays as savings.

// Shopping is what the rival should buy now at a class 0 port, by
// item: holds first, as many as its credits cover above a reserve for
// filling them with goods; once the ship carries all it can, fighters
// and shields with part of what is left. Empty: nothing worth a trip.
// The persona leans the shield floor, the share spent on gear and its
// split between fighters and shields (persona.go).
func Shopping(w *world.World, p agent.Persona) map[string]int {
	holds := w.Holds()
	if holds == 0 || w.Status.Credits == nil || w.Status.ShipLimits == nil {
		return nil
	}
	lim := w.Status.ShipLimits
	spare := w.Credits() - int64(holds)*60 - 1000
	price := func(item string) int64 {
		p := w.Prices[item]
		if p == 0 {
			p = guessPrice[item]
		}
		return int64(p + p/5) // the next ones may cost more
	}
	out := map[string]int{}
	// Under threat a careful rival buys its defence on the same trip as
	// holds, not after: a new ship comes with room for holds and no
	// fighters, and a day's shop trips can all go on holds, leaving it
	// to park unguarded with everything aboard.
	defend := DefenceFighters(w, p, lim.Fighters) > 0
	if room := lim.Holds - holds; room > 0 {
		// The last few holds are worth a trip too, and in an escape pod
		// (room for 4, about 1,000 credits each) every one: a pod's
		// income is its holds, and it must earn a ship.
		need := min(knobs.K.MinBuy, room)
		if w.InPod() {
			need = 1
		}
		// Each new hold needs goods to fill it too: a rival that spends
		// its last credits on holds can't buy a load, and drops every
		// pair it tries for the rest of the day.
		if n := int(min(int64(room), spare/(price("holds")+60))); n >= need {
			out["holds"] = n
			spare -= int64(n) * (price("holds") + 60)
		}
		if !defend {
			return out // holds before anything else
		}
	}
	// Under threat, a careful rival carries fighters against it even
	// while saving: the credits aboard are what a hunter takes. Not
	// with a new ship in reach: they would go with the old one. They
	// come before the shield floor: parked, the fighters are the
	// guards, and a hunter judging a ship counts its class's most
	// shields whatever it carries.
	if _, ship := NextShip(w, p); !ship && w.Status.Fighters != nil {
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

// Shop goes to the nearest class 0 port and buys what Shopping says.
type Shop struct{}

func (*Shop) Name() string { return "shop" }

func (*Shop) Step(ctx context.Context, r *agent.Rival) (agent.Status, error) {
	w := r.W
	shop, path, ok := w.Shop()
	if !ok {
		return agent.Done, nil
	}
	if shop != w.Here {
		if len(path)+2 > w.Turns() {
			return agent.Done, nil // not worth the turns left today
		}
		_, err := r.Do(ctx, "move", map[string]any{"sector": shop})
		if agent.NoRoute(err) {
			r.Logf("shop: %v", err)
			return agent.Done, nil // no way there today
		}
		return agent.Running, err
	}
	want := Shopping(w, r.P)
	if len(want) == 0 {
		return agent.Done, nil
	}
	items := map[string]any{}
	var names []string
	for k, v := range want {
		items[k] = v
		names = append(names, fmt.Sprintf("%s %d", k, v))
	}
	slices.Sort(names)
	d, err := r.Do(ctx, "buy", map[string]any{"items": items})
	if d != nil {
		r.Logf("shop: asked %v, bought %v", names, bought(d.Bought))
	}
	err = declined(r, "shop", err)
	if _, ierr := r.Do(ctx, "info", nil); ierr != nil && err == nil { // what the ship has now
		err = ierr
	}
	return agent.Done, err
}

// bought lists what a buy got, with the prices paid, for the log.
func bought(bs []events.BuyResult) []string {
	var out []string
	for _, b := range bs {
		s := fmt.Sprintf("%s %d", b.Item, b.Count)
		if b.Price != nil {
			s += fmt.Sprintf(" for %d", *b.Price)
		}
		out = append(out, s)
	}
	return out
}

// declined turns a buy the game turned down (not sold here, or short of
// credits) into a finished errand: the game is back at the command
// prompt, and an error would have the brain step the goal again, buying
// the same refused item until the day's failures run out.
func declined(r *agent.Rival, goal string, err error) error {
	var f *agent.Failed
	if errors.As(err, &f) && (f.Done.Reason == events.ReasonRefused || f.Done.Reason == events.ReasonCredits) {
		r.Logf("%s: %v", goal, err)
		return nil
	}
	return err
}
