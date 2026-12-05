package goals

import (
	"context"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/knobs"

	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
)

// knobs.K.ProbesPerHunt is the most probes sent while looking for pairs, before
// the rival goes to see what they found.

// explore takes one step toward finding something: a holo scan where it
// shows unknown sectors, a probe while pairs are scarce, else a move
// toward the most promising unvisited sector. ok false: nothing left to
// look at.
func explore(ctx context.Context, r *agent.Rival, probes *int) (ok bool, err error) {
	w := r.W
	if w.WantHolo() {
		_, err := r.Do(ctx, "scan", map[string]any{"kind": "holo"})
		if err != nil {
			w.MarkHolo() // don't try again here
		}
		return true, err
	}
	if probes != nil && *probes < knobs.K.ProbesPerHunt && w.Probes() > 0 {
		if s := w.ProbeTarget(r.Rand.IntN); s != 0 {
			*probes++
			d, err := r.Do(ctx, "probe", map[string]any{"sector": s})
			if d != nil && d.OK {
				r.Logf("explore: probe to %d", s)
				w.Status.Gear.EtherProbes--
			} else {
				*probes = knobs.K.ProbesPerHunt // out of probes, or no such sector
			}
			return true, err
		}
	}
	p := w.ExploreTarget()
	if p == nil {
		return false, nil
	}
	_, err = r.Do(ctx, "move", map[string]any{"sector": p[0]})
	return true, err
}
