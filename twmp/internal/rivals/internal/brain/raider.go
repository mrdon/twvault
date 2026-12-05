package brain

import (
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/goals"
)

// Raider is a hunting rival's day (a persona that Hunts). It runs a
// merchant's errands, but judges ships and gear as a hunter: it trades
// to fund a warship, then fighters (goals/war.go). Once it carries
// knobs.K.HuntFrom fighters, it hunts first thing each day, for a
// share of its turns that grows with Raid (goals/hunt.go), and trades
// the rest of the day. Hunting comes first because ships sit where
// their traders quit: the longer the day goes on, the more of them
// have moved.
func Raider() Planner {
	hunted := false
	return plan(func(r *agent.Rival) agent.Goal {
		if hunted || !goals.Armed(r.W) || r.W.InPod() {
			return nil
		}
		hunted = true
		return &goals.Hunt{Turns: goals.HuntTurns(r.W, r.P)}
	})
}
