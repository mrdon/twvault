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
// pays for them. The day's shop trips buy them (goals/holds.go) and,
// once those are spent, the realm's own (stocks); in the evening a
// sector's worth makes a trip, and in its last turns one more buys
// fighters to sleep with (night), so little goes to bed aboard as
// credits. Money and turns bound its trips, not a count
// (knobs.K.ClaimTrips is a backstop). Between, it collects the tolls
// its fighters took where a pile is worth the moves
// (goals/collect.go): the listing says where.
type realm struct {
	surveyed bool
	drawn    bool
	stocks   int
	night    bool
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
	if !m.drawn && goals.WantRealmDraw(w, r.P) {
		m.drawn = true // the night's deposit and its interest, for fighters
		return goals.RealmDraw(w)
	}
	if m.collects < knobs.K.CollectTrips && goals.WantCollect(r) {
		m.collects++
		return &goals.Collect{}
	}
	if m.claims < knobs.K.ClaimTrips && goals.WantClaim(r) {
		m.claims++
		return &goals.Claim{}
	}
	if m.stocks < knobs.K.ClaimTrips && goals.WantStock(r) {
		// The day's shop trips (errands) are shared with holds and
		// shields and may all be spent: the realm's own come after.
		m.stocks++
		return &goals.Shop{}
	}
	if !m.night && goals.WantNight(r) {
		m.night = true
		return &goals.Shop{}
	}
	return nil
}
