package brain

import (
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/goals"
	"github.com/mrdon/twvault/twmp/internal/rivals/knobs"
)

// Builder is a build-focus day: the merchant's errands and trading,
// with the estate's slow work (colonists from Terra, products for the
// next citadel level) taking the turns first. The estate's errands run
// on every day of a rival that keeps its money on a planet
// (goals.Vaults; every rival once rich): a planet, a citadel level when
// ready, the treasury, a commission, and a few trips of the slow work,
// so its money is safe whatever the day is about. Only a build day does
// the slow work in earnest, which is why building starts slower than
// trading; a non-builder never does more than goals.VaultTurns a day.
func Builder() Planner { return merchant(&today{}) }

// exposedTrips is the colonist trips, and hauls, a day takes at most
// while the rival's money has no citadel it trusts (goals.Exposed).
const exposedTrips = 15

// estate is the day's planet errands, counted so none runs twice.
type estate struct {
	Genesis, Citadel, Commission, Stash, Colonize, Haul int
	Reward                                              int
	Draw, Drive, Beacon, Sell, RaceDraw                 int
	Spares, Strip                                       int
	Parked, Logged                                      bool
}

func (s *estate) next(r *agent.Rival) agent.Goal {
	w, p := r.W, r.P
	if !goals.Vaults(w, p) || w.InPod() {
		return nil
	}
	if !s.Logged {
		s.Logged = true
		for _, pl := range w.Estate.Planets {
			n := w.Now(pl)
			r.Logf("estate: %s in %d: citadel %d, colonists %dk %v, daily %v, on it %v, treasury %d",
				n.Name, n.Sector, n.Citadel, n.Population(), n.Colonists, n.Daily, n.Amount, n.Treasury)
		}
	}
	// A builder racing for planet bases makes each of them and starts
	// each one's citadel level the day it can; anyone else one a day.
	most := 1
	racing := goals.Racing(w, p)
	if racing {
		most = len(w.Estate.Planets) + 1
	}
	switch {
	case s.Genesis < most && goals.WantGenesis(w, p):
		s.Genesis++
		return &goals.Genesis{}
	case s.Strip < 3 && goals.WantStrip(w, p) != nil:
		// An abandoned base's treasury and colonists, while still its own.
		s.Strip++
		return &goals.Strip{Planet: goals.WantStrip(w, p)}
	case s.Citadel < most && goals.WantCitadel(w, p) != nil:
		s.Citadel++
		return &goals.Citadel{}
	case s.Reward < 1 && goals.WantReward(w, p) > 0:
		s.Reward++ // police rewards up to the commission's alignment (goals/bounty.go)
		return &goals.Reward{}
	case s.Commission < 1 && goals.WantCommission(w, p):
		s.Commission++
		return &goals.Commission{}
	case s.Draw < 1 && goals.WantDraw(w, p) > 0:
		s.Draw++
		return &goals.Stash{Draw: goals.WantDraw(w, p)}
	case s.RaceDraw < 2 && goals.WantRaceDraw(w, p) > 0:
		// Products wait on money banked or in a treasury (race.go).
		s.RaceDraw++
		if w.Bank > 0 {
			return &goals.RaceDraw{Need: goals.WantRaceDraw(w, p)}
		}
		return &goals.Stash{Draw: goals.WantRaceDraw(w, p)}
	case s.Drive < 1 && goals.WantDrive(w, p):
		s.Drive++
		return &goals.Drive{}
	case s.Beacon < 4 && goals.WantBeacon(w):
		s.Beacon++
		return &goals.Beacon{}
	case s.Stash < 2 && goals.WantStash(w, p):
		s.Stash++
		return &goals.Stash{}
	}
	trips, hauls, sells := s.budget(r)
	if pl := goals.WantColonize(w, p); pl != nil && s.Colonize < trips {
		if s.Haul < hauls && goals.HaulFirst(w, p, pl) {
			s.Haul++
			return &goals.Haul{}
		}
		s.Colonize++
		return &goals.Colonize{Planet: pl}
	}
	if s.Sell < sells && goals.WantSell(w, p) {
		s.Sell++
		return &goals.Sell{}
	}
	if s.Haul < hauls && goals.WantHaul(w, p) {
		s.Haul++
		return &goals.Haul{}
	}
	if r.Focus == agent.Build && goals.Builder(p) && goals.Waiting(w, p) && knobs.K.RestTurns > 0 && w.TurnsUsed() >= knobs.K.RestTurns {
		// Nothing to do for the estate but wait on a citadel: a builder
		// plays a short day, as players do, after parking or going to its
		// citadel's bed if it would.
		if g := goals.Night(r); !s.Parked && g != nil {
			s.Parked = true
			return g // in a citadel when it can (remain.go), or parked
		}
		w.Estate.Resting = true
		r.Logf("rest: waiting on a citadel, %d turns played", w.TurnsUsed())
		return &goals.Rest{} // ends the trading under way; the planner then ends the day
	}
	return nil
}

// budget is the day's colonist trips, hauls and product sales at most.
func (s *estate) budget(r *agent.Rival) (trips, hauls, sells int) {
	w, p := r.W, r.P
	racing := goals.Racing(w, p)
	// A build day's turns go to the estate first; any other day spares
	// it a trip or two, so a planet kept for its treasury still grows to
	// the citadel that makes it safe.
	trips, hauls, sells = 2, 1, 0
	if r.Focus == agent.Build {
		trips, hauls = knobs.K.ColonizeTrips, 3
	}
	if most := goals.VaultTurns(p); most > 0 {
		// A non-builder's planet is a safe, not its game: a few trips
		// a day until the citadel is up, bounded in turns, so trading
		// (or hunting, or stealing) keeps the day.
		trips, hauls = 4, 6
		if w.EstateTurns() >= most {
			trips, hauls = 0, 0
		}
	}
	if goals.Exposed(w, p) {
		// Until there is a citadel to keep the money in, the tax takes
		// a tenth of it every night: the planet's work comes first, as
		// many trips as it takes (a level 1 citadel is ten colonist
		// trips and a dozen hauls in a 60-hold ship), whatever the
		// persona or the day's focus.
		trips, hauls = exposedTrips, exposedTrips
	}
	if w.HasDrive() {
		// The ISS stage: the planets are the day's work, whatever its
		// focus; a strong trader keeps half the day for its pairs.
		trips, hauls, sells = knobs.K.ColonizeTripsISS, 3, 6
		if p.Trade >= 8 {
			trips, sells = trips/2, 3
		}
	}
	if racing {
		// The bases are the race: colonists and products take the day
		// whenever a planet can use them, whatever the focus; trading
		// keeps what they leave (the credits pay only for torpedoes
		// and products, and the treasury holds millions).
		trips, hauls = max(trips, knobs.K.BaseTrips), max(hauls, knobs.K.BaseTrips)
		if goals.RaceShort(w, p) && w.Turns() >= 0 && w.EstateTurns()*100 >= (w.TurnsUsed()+w.Turns())*knobs.K.BaseShare {
			// Short of the money for the next torpedo and products, it
			// trades half the day: in a season a racing baron with 40
			// holds spent six whole days on colonist trips, earned
			// nothing, and its second and third planets waited a week
			// for their products.
			trips, hauls = 0, 0
		}
	}
	if goals.TerraScarce(w) {
		// Terra runs dry most days (world/terra.go): a trip or two at
		// the day's start gets what there is, and the turns go to the
		// products and trading instead of landings for nothing.
		trips = min(trips, knobs.K.TerraScarceTrips)
	}
	return trips, hauls, sells
}

// early is a colonist trip before the day's other errands, when Terra
// ran dry lately (goals.TerraContested): its colonists go to whoever
// comes first after the night's growth, so the trips go first.
func (s *estate) early(r *agent.Rival) agent.Goal {
	w, p := r.W, r.P
	if !goals.TerraContested(w) || !goals.Vaults(w, p) || w.InPod() {
		return nil
	}
	if trips, _, _ := s.budget(r); s.Colonize >= trips {
		return nil
	}
	if pl := goals.WantColonize(w, p); pl != nil {
		s.Colonize++
		r.Logf("colonize: early, Terra ran dry lately %v", w.Estate.TerraDry)
		return &goals.Colonize{Planet: pl}
	}
	return nil
}

// spare is the estate's slow work for turns trading has no use for (no
// pair worth working, nothing left to explore): seasons parked barons
// with ~60 turns unplayed. A builder's planets, or any rival's still
// without a citadel it trusts, take them; a non-builder's planet is
// otherwise a safe, kept to goals.VaultTurns. Counted, so a trip that
// fails at once can't loop.
func (s *estate) spare(r *agent.Rival) agent.Goal {
	w, p := r.W, r.P
	if s.Spares >= spareTrips || !goals.Vaults(w, p) || w.InPod() || !goals.Builder(p) && !goals.Exposed(w, p) {
		return nil
	}
	if pl := goals.WantColonize(w, p); pl != nil {
		s.Spares++
		return &goals.Colonize{Planet: pl}
	}
	if goals.WantHaul(w, p) {
		s.Spares++
		return &goals.Haul{}
	}
	return nil
}

// spareTrips bounds a day's spare estate trips.
const spareTrips = 10
