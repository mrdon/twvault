package brain

import (
	"encoding/json"
	"time"

	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
)

// A rival plays its day in slices around the human's turns (docs/
// server.md, "Rivals"), each a new session. Without the day so far
// every slice started the day over: it chose a focus again, hunted
// first again and ran the morning's errands again, and on a 100-turn
// slice that took most of its turns (production, December 2026: a
// pirate's slice was 62 turns of hunting and 9 of trading). today is
// what a slice leaves the next one of the same game day: the focus and
// the errands and hunts already done. It is kept in the rival's
// memory (world.Plan) and dropped when the date moves on.
type today struct {
	Focus   agent.Focus
	Errands errands
	Breaks  int // breakouts tried (cornered.go)
	Raider  raiderDay
	Thief   thiefDay
}

// raiderDay is the Raider's day so far (raider.go).
type raiderDay struct {
	Hunted, Shopped, Back, Dug bool
	ArmFor                     string // the hunt ended to arm for this trader
	Left                       int    // the hunt's turns unspent
}

// thiefDay is the Thief's day so far (thief.go).
type thiefDay struct{ Jettisoned, Busted, Stole bool }

// resume is the rival's day so far: what an earlier slice of today
// kept, or a new day.
func resume(r *agent.Rival) *today {
	t := &today{}
	date := r.W.Date.Format(time.DateOnly)
	if r.W.PlanDate != date || len(r.W.Plan) == 0 {
		return t
	}
	if err := json.Unmarshal(r.W.Plan, t); err != nil {
		r.Logf("today: the day so far can't be read, starting it over: %v", err)
		return &today{}
	}
	t.nightfall()
	return t
}

// nightfall readies a resumed day's slice to end safe as the last one
// did: the human plays next whatever slice this is, so what a rival
// does at a night's end (bank, go to its planet or citadel, the
// realm's night) is open to each slice again.
func (t *today) nightfall() {
	t.Errands.Banks = 0
	t.Errands.Estate.Parked = false
	t.Errands.Realm.Night = false
}

// keep puts the day so far in the rival's memory, for its next slice
// today. A day that never chose a focus (out of turns at login) keeps
// nothing.
func keep(r *agent.Rival, t *today) {
	if t == nil || t.Focus == "" {
		return
	}
	b, err := json.Marshal(t)
	if err != nil {
		r.Logf("today: can't keep the day so far: %v", err)
		return
	}
	r.W.Plan, r.W.PlanDate = b, r.W.Date.Format(time.DateOnly)
}
