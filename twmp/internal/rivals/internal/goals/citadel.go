package goals

import (
	"context"

	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/world"
)

// WantCitadel says which planet can build its citadel's next level now,
// by the rival's own reckoning of what is on it, up to the level the
// persona builds to (topLevel); nil for none.
func WantCitadel(w *world.World, pr agent.Persona) *world.Planet {
	for _, p := range w.Estate.Planets {
		n := w.Now(p)
		need, ok := citadelNeed[n.Citadel+1]
		if !ok || n.Citadel >= topLevel(w, pr) || p.Number == 0 || n.BuildDays > 0 || n.Population() < need[0] ||
			!inTime(w, n, n.Citadel+1) {
			continue
		}
		if n.Amount[0] >= need[1] && n.Amount[1] >= need[2] && n.Amount[2] >= need[3] {
			return p
		}
	}
	return nil
}

// Citadel lands on a planet and builds its citadel's next level.
type Citadel struct{ tried bool }

func (*Citadel) Name() string { return "citadel" }

func (c *Citadel) Step(ctx context.Context, r *agent.Rival) (agent.Status, error) {
	w := r.W
	p := WantCitadel(w, r.P)
	if p == nil || c.tried {
		if w.Landed() != nil {
			_, err := r.Do(ctx, "liftoff", nil)
			return agent.Done, err
		}
		return agent.Done, nil
	}
	if here, err := travel(ctx, r, p.Sector); !here {
		if agent.NoRoute(err) || unsafe(err) {
			return agent.Done, nil
		}
		return agent.Running, err
	}
	if w.Landed() == nil {
		return agent.Running, landOn(ctx, r, p)
	}
	c.tried = true
	d, err := r.Do(ctx, "build_citadel", nil)
	if d != nil && d.OK {
		r.Logf("citadel: %s building level %d", p.Name, w.Now(p).Citadel+1)
	} else if d != nil {
		r.Logf("citadel: %s: %s", p.Name, d.Error)
	}
	if unsafe(err) {
		err = nil
	}
	return agent.Running, err
}
