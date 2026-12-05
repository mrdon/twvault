package brain

import (
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/goals"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/knobs"
)

// Builder is a build-focus day: the merchant's errands and trading,
// with the estate's slow work (colonists from Terra, products for the
// next citadel level) taking the turns first. The estate's errands run
// on every day of a vault-minded rival (estate.next): a planet once
// rich, a citadel level when ready, the treasury, a commission, and a
// trip or two of the slow work, so its money is safe whatever the day
// is about. Only a build day does the slow work in earnest, which is
// why building starts slower than trading.
func Builder() Planner { return plan(nil) }

// estate is the day's planet errands, counted so none runs twice.
type estate struct {
	genesis, citadel, commission, stash, colonize, haul int
	parked                                              bool
}

func (s *estate) next(r *agent.Rival) agent.Goal {
	w, p := r.W, r.P
	if !goals.VaultMinded(p) || w.InPod() {
		return nil
	}
	switch {
	case s.genesis < 1 && goals.WantGenesis(w, p):
		s.genesis++
		return &goals.Genesis{}
	case s.citadel < 1 && goals.WantCitadel(w) != nil:
		s.citadel++
		return &goals.Citadel{}
	case s.commission < 1 && goals.WantCommission(w, p):
		s.commission++
		return &goals.Commission{}
	case s.stash < 2 && goals.WantStash(w, p):
		s.stash++
		return &goals.Stash{}
	}
	// A build day's turns go to the estate first; any other day spares
	// it a trip or two, so a planet kept for its treasury still grows to
	// the citadel that makes it safe.
	trips, hauls := 2, 1
	if r.Focus == agent.Build {
		trips, hauls = knobs.K.ColonizeTrips, 3
	}
	if pl := goals.WantColonize(w); pl != nil && s.colonize < trips {
		s.colonize++
		return &goals.Colonize{Planet: pl}
	}
	if s.haul < hauls && goals.WantHaul(w) {
		s.haul++
		return &goals.Haul{}
	}
	if r.Focus == agent.Build && goals.Waiting(w) && knobs.K.RestTurns > 0 && w.TurnsUsed() >= knobs.K.RestTurns {
		// Nothing to do for the estate but wait on a citadel: a builder
		// plays a short day, as players do, after parking if it would.
		if !s.parked && goals.Wary(r) {
			s.parked = true
			return &goals.Park{}
		}
		w.Estate.Resting = true
		r.Logf("rest: waiting on a citadel, %d turns played", w.TurnsUsed())
		return &goals.Rest{} // ends the trading under way; the planner then ends the day
	}
	return nil
}
