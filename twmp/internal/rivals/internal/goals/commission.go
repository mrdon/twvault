package goals

import (
	"context"

	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/knobs"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
)

// commissionAt is the alignment from which the Federation grants a
// commission (measured: 100 refused, 500 granted). A trader gains a
// point for each 1,500 credits of tax paid and 10 for each planet made.
const commissionAt = 500

// WantCommission says whether to apply for a Federal commission: a
// builder rich enough for the Imperial StarShip, whose 150 holds carry
// colonists, with the alignment for it.
func WantCommission(w *world.World, p agent.Persona) bool {
	a := w.Status.Alignment
	if !Builder(p) || w.Estate.Commissioned || a == nil || *a < commissionAt || w.StarDock() == 0 || w.InPod() {
		return false
	}
	// The commission is free: a rival going for the ISS applies as soon
	// as its alignment allows, so the ship waits only on money.
	return starShipStage(p) || w.Wealth() >= starShipPrice+int64(knobs.K.StarShipSpare)
}

// Commission applies for one at the StarDock's police.
type Commission struct{}

func (*Commission) Name() string { return "commission" }

func (*Commission) Step(ctx context.Context, r *agent.Rival) (agent.Status, error) {
	if here, err := travel(ctx, r, r.W.StarDock()); !here {
		if agent.NoRoute(err) || unsafe(err) {
			return agent.Done, nil
		}
		return agent.Running, err
	}
	d, err := r.Do(ctx, "commission", nil)
	if d != nil && d.OK {
		r.W.Estate.Commissioned = true
		r.Logf("commission: granted")
	} else if d != nil {
		r.Logf("commission: %s", d.Error)
	}
	if unsafe(err) {
		err = nil
	}
	return agent.Done, err
}
