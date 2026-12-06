package goals

import (
	"context"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
)

// pursuit follows a ship that warped out after an attack. In 1.03d a
// ship that lives through an attack warps out to a neighbouring sector
// ("Bob warps out of the sector!", measured: 641 to 809), so a second
// attack where it was finds nothing. Its shields are gone and its
// fighters thinned, so the next attack is the cheap one: look in the
// neighbours, nearest first, where it may be hunted.
type pursuit struct {
	from   int   // the sector it warped out of
	search []int // neighbours still to look in
}

func (p *pursuit) on() bool { return p.from != 0 }

func (p *pursuit) start(r *agent.Rival, t *world.Prey) {
	w := r.W
	p.from, p.search = w.Here, nil
	for _, n := range w.Neighbours(w.Here) {
		if huntable(w, world.Prey{Sector: n}) {
			p.search = append(p.search, n)
		}
	}
	r.Logf("hunt: %s warped out of %d: looking in %v", t.Name, w.Here, p.search)
}

// pursue takes one step of the search: the target found here becomes
// the target here again, else the next neighbour.
func (g *Hunt) pursue(ctx context.Context, r *agent.Rival) error {
	w, t, p := r.W, g.target, &g.pursuit
	if s := w.Others[t.Name]; s != nil && s.Sector == w.Here && w.Here != p.from {
		r.Logf("hunt: found %s in %d", t.Name, w.Here)
		t.Sector = w.Here
		*p = pursuit{}
		return nil
	}
	if len(p.search) == 0 {
		g.giveUp(r, "warped out, not found nearby")
		*p = pursuit{}
		return nil
	}
	n := p.search[0]
	p.search = p.search[1:]
	d, err := r.Do(ctx, "move", map[string]any{"sector": n})
	if d != nil && (d.Reason == events.ReasonNoRoute || d.Reason == events.ReasonRefused) {
		return nil
	}
	if err != nil && atEncounter(r) && w.Encounter.Kind == "" {
		// Guards: not worth a fight for a ship that may not be there.
		r.Logf("hunt: guards in %d while following %s: next", n, t.Name)
		_, err = r.Do(ctx, "retreat", nil)
	}
	return err
}
