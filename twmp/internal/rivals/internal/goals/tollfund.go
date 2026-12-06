package goals

import (
	"context"

	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
)

// A rival walled in by a toll it can't pay from the credits aboard
// (brain/cornered.go) may still have the money: in the treasury of a
// planet inside the wall. Calibration seasons had merchants with
// millions in their citadels sit behind a 300-credit toll for days,
// as their money was kept off the ship (goals/bank.go). A veteran
// lands, takes what the wall asks, and pays.

// TollFund is the planet of the rival's estate, in reach without
// crossing unsafe sectors, whose treasury holds need credits; nil if
// none.
func TollFund(w *world.World, need int64) *world.Planet {
	reach := w.Reach(w.Here)
	for _, pl := range w.Estate.Planets {
		if pl.Number <= 0 || w.Now(pl).Treasury < need {
			continue
		}
		if _, ok := reach[pl.Sector]; ok {
			return pl
		}
	}
	return nil
}

// Fund draws Need credits from the treasury of Planet: to it, landed,
// withdrawn, and off again.
type Fund struct {
	Need   int64
	Planet *world.Planet
	done   bool
}

func (*Fund) Name() string { return "fund" }

func (f *Fund) Step(ctx context.Context, r *agent.Rival) (agent.Status, error) {
	w := r.W
	if f.done || f.Planet == nil {
		if w.Landed() != nil {
			_, err := r.Do(ctx, "liftoff", nil)
			return agent.Done, err
		}
		return agent.Done, nil
	}
	if here, err := travel(ctx, r, f.Planet.Sector); !here {
		if agent.NoRoute(err) || unsafe(err) {
			return agent.Done, nil
		}
		return agent.Running, err
	}
	if w.Landed() == nil {
		return agent.Running, landOn(ctx, r, f.Planet)
	}
	f.done = true
	d, err := r.Do(ctx, "treasury", map[string]any{"withdraw": min(w.Now(f.Planet).Treasury, f.Need)})
	if d != nil {
		r.Logf("fund: drawing %d at %s for a toll: ok %v %s", f.Need, f.Planet.Name, d.OK, d.Error)
	}
	if unsafe(err) {
		err = nil
	}
	return agent.Running, err
}
