package brain

import (
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/goals"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/knobs"
)

// plunder is a raiding rival's planet raids (goals/plunder.go), an
// errand of every day whatever its focus: up to PlanetTrips planets a
// day, once it carries a hunter's fighters. On a hunting day the hunt
// goes first (ships move; planets don't), so the raids wait until the
// hunt's share of the turns is spent.
type plunder struct{ trips int }

func (m *plunder) next(r *agent.Rival) agent.Goal {
	w := r.W
	if !goals.RaidsPlanets(r.P) || w.InPod() || !goals.Armed(w) || m.trips >= knobs.K.PlanetTrips {
		return nil
	}
	if goals.RealmWants(w, r.P) {
		// A warlord's fighters aboard are bought for its realm: carried
		// to a raid they made it "armed" (a StarMaster's 1,300 on the way
		// to its claims), and three of five seasons it flew them at
		// Ferrengal and lost the ship.
		return nil
	}
	if r.Focus == agent.Raid && w.TurnsUsed() < goals.HuntTurns(w, r.P) {
		return nil
	}
	if goals.PickPrize(w, r.P) == nil {
		return nil
	}
	m.trips++
	return &goals.Plunder{}
}
