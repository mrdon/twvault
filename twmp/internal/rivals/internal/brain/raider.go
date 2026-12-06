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
//
// A hunt that ends to arm for a ship it found too strong (goals/arm.go)
// is followed by the shop errand, if the errands haven't run it
// already, and a hunt back for that ship once the fighters are aboard:
// tomorrow it may be cloaked.
func Raider() Planner {
	var hunt *goals.Hunt
	shopped, back, dug := false, false, false
	return plan(func(r *agent.Rival) agent.Goal {
		w := r.W
		switch {
		case w.InPod():
			return nil
		case hunt == nil:
			if !goals.Armed(w) {
				return nil
			}
			hunt = &goals.Hunt{Turns: goals.HuntTurns(w, r.P)}
			return hunt
		case hunt.ArmFor == "" || back:
			// The experience leader asleep in its citadel, out of the
			// hunt's reach: dig it out (goals/digout.go).
			if who, _ := goals.WantDigOut(w, r.P); who != "" && !dug {
				dug = true
				return &goals.DigOut{Who: who, Turns: goals.HuntTurns(w, r.P)}
			}
			return nil
		case goals.ArmedFor(w, hunt.ArmFor):
			back = true
			return goals.ReturnHunt(w, hunt)
		case !shopped:
			shopped = true
			return &goals.Shop{}
		}
		back = true
		r.Logf("hunt: could not arm for %s today: %d fighters aboard", hunt.ArmFor, w.Fighters())
		return nil
	})
}
