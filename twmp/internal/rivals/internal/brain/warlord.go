package brain

import (
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/goals"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/knobs"
)

// realm is a warlord's errands (goals/realm.go), on every day whatever
// its focus, as a builder's estate is: a rival reaching for area of
// control lists its fighters first thing (free) to learn what it lost
// overnight, then, whenever its shopping has left it a trip's worth of
// fighters, drops them in the sectors around its pair. Its trading
// pays for them; the shop trips buy them (goals/holds.go). Between,
// it collects the tolls its fighters took where a pile is worth the
// moves (goals/collect.go): the listing says where.
type realm struct {
	surveyed bool
	claims   int
	collects int
}

func (m *realm) next(r *agent.Rival) agent.Goal {
	w := r.W
	if !goals.Warlord(w, r.P) || w.InPod() {
		return nil
	}
	if !m.surveyed && goals.WantSurvey(w, r.P) {
		m.surveyed = true
		return &goals.Survey{}
	}
	if m.collects < knobs.K.CollectTrips && goals.WantCollect(r) {
		m.collects++
		return &goals.Collect{}
	}
	if m.claims < knobs.K.ClaimTrips && goals.WantClaim(r) {
		m.claims++
		return &goals.Claim{}
	}
	return nil
}
