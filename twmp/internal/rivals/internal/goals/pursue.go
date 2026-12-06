package goals

import (
	"context"
	"slices"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
)

// pursuit follows a ship that warped out after an attack. In 1.03d a
// ship that lives through an attack warps out to a neighbouring sector
// ("Bob warps out of the sector!", measured: 641 to 809), so a second
// attack where it was finds nothing. Its shields are gone and its
// fighters thinned, so the next attack is the cheap one: look in the
// neighbours, nearest first, where it may be hunted. Looking costs no
// moves when the hunter can see next door: one holo scan (a turn)
// shows every neighbour, a probe (no turns) one each. Only a hunter
// with neither goes into each neighbour in turn.
type pursuit struct {
	from   int   // the sector it warped out of
	search []int // neighbours still to look in
	holo   bool  // holo scanned from where it warped out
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
	if s := w.Others[t.Name]; s != nil && w.Age(s.Date) == 0 && s.Sector != p.from && slices.Contains(w.Neighbours(p.from), s.Sector) && huntable(w, world.Prey{Sector: s.Sector}) {
		r.Logf("hunt: %s seen in %d from afar: going after it", t.Name, s.Sector)
		t.Sector = s.Sector
		*p = pursuit{}
		return nil
	}
	if w.Here == p.from {
		switch {
		case p.holo:
			g.giveUp(r, "warped out, not seen next door")
			*p = pursuit{}
			return nil
		case w.Scanner() == "holo":
			p.holo = true
			_, err := r.Do(ctx, "scan", map[string]any{"kind": "holo"})
			return err
		case w.Probes() > 0:
			for len(p.search) > 0 && w.ProbeStops(p.search[0]) {
				p.search = p.search[1:] // guards: they destroy the probe, and would stop the ship
			}
			if len(p.search) == 0 {
				g.giveUp(r, "warped out, not seen next door")
				*p = pursuit{}
				return nil
			}
			n := p.search[0]
			g.prowl.probes++
			if ok, err := sendProbe(ctx, r, n, []int{n}); ok || err != nil {
				p.search = p.search[1:]
				return err
			}
			// None went out: look by going there.
		}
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
