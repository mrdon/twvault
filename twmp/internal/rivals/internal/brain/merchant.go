package brain

import (
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/goals"
	"github.com/mrdon/twvault/twmp/internal/rivals/knobs"
)

// errands are the trips a rival leaves its trading for: a better ship
// at the Shipyards, a holo scanner and probes at the Hardware Emporium,
// the bank before the day ends (credits aboard are taxed at login),
// holds (or, with the holds full, fighters and shields) at a class 0
// port, or looking for the StarDock once there is money for a ship.
// Each has trips a day at most, so a rival whose errand keeps failing
// can't shuttle back and forth all day.
//
// Under threat a cautious rival also recalls last night's guards first
// thing and parks out of the way at the day's end (goals/park.go).
// These are errands of every day, whatever its focus: a rival's safety
// can't wait for a defend day.
type errands struct {
	shops, yards, outfits, banks int
	cloakTrips                   int
	armour, fortify              int
	scouted, outlawed, busted    bool
	// veteran is the day's purchase of experience (goals/veteran.go):
	// trips made, and the experience before the last, so a trip that
	// gains nothing ends it.
	vetTrips, vetExp, vetDraws int
	vetDone                    bool
	estate                     estate
	realm                      realm
	plunder                    plunder
}

func (e *errands) next(r *agent.Rival) agent.Goal {
	switch {
	case goals.WantUnpark(r.W):
		return &goals.Unpark{} // before anything moves the ship
	}
	if g := e.estate.early(r); g != nil {
		return g // Terra ran dry lately: colonists before the others take them
	}
	switch {
	case (e.yards < knobs.K.ShipyardTrips || r.W.InPod() && e.yards <= knobs.K.ShipyardTrips) && goals.WantShipyard(r.W, r.P):
		// An escape pod gets a trip more: the trips may have gone on
		// the ship it lost today.
		e.yards++
		return &goals.Shipyard{}
	case e.armour < 1 && goals.WantArmour(r.W, r.P):
		e.armour++ // shields before trading on, once hit (goals/survive.go)
		return &goals.Armour{}
	case e.banks < knobs.K.BankTrips && goals.WantBank(r.W):
		e.banks++
		return &goals.Bank{}
	case !e.busted && goals.Outlaw(r.P) && goals.WantPlanetBust(r.W, r.P):
		e.busted = true // too good for one jettison: planet busts first
		return &goals.PlanetBust{}
	case !e.outlawed && goals.WantOutlaw(r.W, r.P):
		e.outlawed = true // a hunter staying below 0 alignment (goals/outlaw.go)
		return &goals.Jettison{}
	case e.cloakTrips < cloakTrips && goals.WantCloakTrip(r.W, r.P):
		// Rich since the day's outfit trip: tonight's cloak, before
		// the slice ends with the human to play next (goals/outfit.go).
		e.cloakTrips++
		return &goals.Outfit{}
	case goals.WantRemain(r):
		return &goals.Remain{} // a citadel in reach: before parking
	case goals.WantPark(r):
		return &goals.Park{}
	case e.fortify < 1 && goals.WantFortify(r.W, r.P):
		e.fortify++ // a fat treasury's guard against a known raider (goals/vaultsafe.go)
		return &goals.Fortify{}
	case !e.vetDone && goals.WantExperience(r.W, r.P):
		if g := e.veteran(r); g != nil {
			return g
		}
	case e.outfits < knobs.K.OutfitTrips && goals.WantOutfit(r.W, r.P):
		e.outfits++
		return &goals.Outfit{}
	case e.shops < knobs.K.ShopTrips && len(goals.Shopping(r.W, r.P)) > 0:
		e.shops++
		return &goals.Shop{}
	case !e.scouted && goals.WantScout(r.W):
		e.scouted = true
		turns := goals.ScoutTurns(r)
		if r.W.Wealth() >= int64(knobs.K.RichScout) {
			turns *= 4 // money it can't spend: the StarDock is worth the day
		}
		return &goals.Scout{Turns: turns}
	}
	if g := e.estate.next(r); g != nil { // builder.go (early ones above)
		return g
	}
	if g := e.plunder.next(r); g != nil { // plunder.go
		return g
	}
	return e.realm.next(r) // warlord.go
}

// cloakTrips bounds a day's extra Emporium trips for a cloak, so a
// rival whose trip keeps failing can't shuttle all day.
const cloakTrips = 2

// veteran is the next errand of buying experience, nil once the day's
// trips are spent or a trip gained nothing (no way to the Emporium, or
// no sector to bust in): the day goes back to trading.
func (e *errands) veteran(r *agent.Rival) agent.Goal {
	x := r.W.Experience()
	if e.vetTrips >= knobs.K.ExpTrips || e.vetTrips > 0 && x <= e.vetExp {
		e.vetDone = true
		return nil
	}
	g := goals.BuyExperience(r.W, r.P, e.vetTrips > 0 || e.vetDraws > 0)
	if g == nil {
		e.vetDone = true
		return nil
	}
	if _, draw := g.(*goals.Stash); draw {
		if e.vetDraws++; e.vetDraws > 2 {
			e.vetDone = true // two draws with no trip between: the treasury can't be reached
			return nil
		}
	} else {
		e.vetDraws = 0
		if e.vetTrips == 0 {
			r.Logf("veteran: buying %d experience (has %d, money %d of %d)", r.W.Wins.Experience-x, x,
				r.W.Wealth()+r.W.Treasuries(), r.W.Wins.Money)
		}
		e.vetTrips++
		e.vetExp = x
	}
	return g
}

// Merchant is the trading rival's day: trade a pair, and leave it
// whenever an errand pays.
func Merchant() Planner { return plan(nil) }

// plan is a day of errands and trading. extra, if set, is asked for a
// goal whenever no errand is due, before trading (re)starts: a focus's
// own work (Raider's hunt).
func plan(extra func(r *agent.Rival) agent.Goal) Planner {
	var e errands
	var pending agent.Goal
	trade := &goals.Trade{Until: func(r *agent.Rival) bool {
		pending = e.next(r)
		return pending != nil
	}, Urgent: func(r *agent.Rival) bool { return goals.WantPark(r) || goals.WantRemain(r) }}
	var last agent.Goal
	breaks := 0 // breakouts tried today (cornered.go)
	return func(r *agent.Rival) agent.Goal {
		if r.W.Parked || r.W.Estate.Resting {
			return nil // parked for the night, guards out, or resting: the day is over
		}
		if _, out := last.(*breakout); !out && breaks < breakouts && Boxed(r.W) {
			// Walled in by guards or tolls (cornered.go): no errand or
			// pair outside can be reached until it breaks out.
			breaks++
			pending = nil
			last = &breakout{}
			return last
		}
		g := pending
		pending = nil
		if g == nil {
			g = e.next(r)
		}
		if g == nil && extra != nil {
			g = extra(r)
		}
		switch {
		case g != nil:
			last = g
		case last == trade:
			// Trading ran out of pairs and places to look with turns
			// to spare: the estate's slow work takes them (builder.go),
			// and the day still ends in a citadel, or parked.
			if last = e.estate.spare(r); last == nil {
				if last = goals.Night(r); last == nil {
					return nil
				}
			}
		default:
			last = trade
		}
		return last
	}
}
