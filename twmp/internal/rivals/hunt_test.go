package rivals_test

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/game"
	"github.com/mrdon/twvault/twmp/internal/rivals"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/brain"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/goals"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/knobs"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
)

// steps is a scripted goal: one func per step.
type steps []func(context.Context, *agent.Rival)

func (*steps) Name() string { return "script" }

func (s *steps) Step(ctx context.Context, r *agent.Rival) (agent.Status, error) {
	if len(*s) == 0 {
		return agent.Done, nil
	}
	(*s)[0](ctx, r)
	*s = (*s)[1:]
	return agent.Running, nil
}

// scripted plays the goals in order, then quits.
func scriptedGoals(gs ...agent.Goal) func() {
	return rivals.SetPlanner(func(rivals.Day) brain.Planner {
		return func(*agent.Rival) agent.Goal {
			if len(gs) == 0 {
				return nil
			}
			g := gs[0]
			gs = gs[1:]
			return g
		}
	})
}

// A hunter goes after a ship parked behind its trader's guards: it
// dares the guarded sector, fights the guards at the encounter instead
// of retreating, and attacks the ship. The knobs are loosened so a new
// trader's 30 fighters are enough to try. Set TWMP_RIVALS_HUNT=1 (it
// plays two sessions on the emulator).
func TestHuntPastGuards(t *testing.T) {
	if os.Getenv("TWMP_RIVALS_HUNT") == "" {
		t.Skip("set TWMP_RIVALS_HUNT=1")
	}
	knobs.K.HuntFrom, knobs.K.HuntKeep, knobs.K.HuntMargin, knobs.K.GuardMargin = 1, 0, 0, 15
	t.Cleanup(func() { knobs.K = knobs.Default })
	v, dir := newUniverse(t)
	park := 21 // a sector a few warps from Sol, outside FedSpace (COMBAT.md probes)
	day := func(name string, g ...agent.Goal) string {
		defer scriptedGoals(g...)()
		var log strings.Builder
		rep, err := rivals.PlayDay(context.Background(), rivals.Day{Version: v, GameDir: dir, Name: name,
			Ship: "Hull", Seed: 1, Date: game.GameNow(dir), Wall: 5 * time.Minute,
			Logf: func(f string, a ...any) {
				t.Logf(f, a...)
				log.WriteString(strings.TrimSpace(f) + "\n")
			}})
		if err != nil {
			t.Fatalf("%s: %v (%+v)", name, err, rep)
		}
		return log.String()
	}
	day("Vic Target", &steps{
		func(ctx context.Context, r *agent.Rival) { r.Do(ctx, "move", map[string]any{"sector": park}) },
		func(ctx context.Context, r *agent.Rival) {
			r.Do(ctx, "deploy", map[string]any{"item": "fighters", "count": 15})
		},
	})
	log := day("Hun Raider", &steps{
		// What a probe would have shown it this morning.
		func(ctx context.Context, r *agent.Rival) {
			r.W.Others = map[string]*world.Sighting{"Vic Target": {Sector: park, Date: r.W.Date.Format(time.DateOnly),
				Fighters: 15, ShipType: "Merchant Cruiser"}}
			r.W.Guards = map[int]world.Guard{park: {Owner: "Vic Target", Count: 15}}
			r.W.Danger = map[int]bool{park: true}
		},
	}, &goals.Hunt{Turns: 30})
	for _, want := range []string{"going in past the guards", "fighting %d guards", "attack %d on"} {
		if !strings.Contains(log, want) {
			t.Errorf("the hunter's log has no %q", want)
		}
	}
}
