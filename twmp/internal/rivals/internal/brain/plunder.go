package brain

import (
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/goals"
	"github.com/mrdon/twvault/twmp/internal/rivals/knobs"
)

// plunder is a raiding rival's planet raids (goals/plunder.go), an
// errand of every day whatever its focus: up to PlanetTrips planets a
// day, once it carries a hunter's fighters. On a hunting day the hunt
// goes first (ships move; planets don't), so the raids wait until the
// hunt's share of the turns is spent.
type plunder struct{ Trips int }

func (m *plunder) next(r *agent.Rival) agent.Goal {
	w := r.W
	if !goals.RaidsPlanets(r.P) || w.InPod() || !goals.Armed(w) || m.Trips >= knobs.K.PlanetTrips {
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
	if pl := goals.WantRevisit(w, r.P); pl != nil {
		// A look at a base it abandoned, every few days: someone may
		// have claimed it and built it up (goals/abandon.go).
		m.Trips++
		r.Logf("plunder: back to look at %s in %d, abandoned %s", pl.Name, pl.Sector, pl.Left)
		return goals.Revisit(w, pl)
	}
	if goals.PickPrize(w, r.P) == nil {
		return nil
	}
	m.Trips++
	return &goals.Plunder{}
}
