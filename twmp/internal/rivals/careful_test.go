package rivals_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/game"
	"github.com/mrdon/twvault/twmp/internal/rivals"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/brain"
)

// TestCarefulSurvives sets two scripted attackers on two merchants that
// both believe an armed trader is about: one careful (Caution 9), one
// reckless (0). Both play their real day; then each attacker, with
// the same fighters, goes straight to where its victim quit and
// attacks: through the guards, if any, then the ship. The careful one
// should park with its fighters on guard and survive; the reckless one
// should lose its ship. Set TWMP_RIVALS_CAREFUL=1 to run it (minutes).
func TestCarefulSurvives(t *testing.T) {
	if os.Getenv("TWMP_RIVALS_CAREFUL") == "" {
		t.Skip("set TWMP_RIVALS_CAREFUL=1")
	}
	v, dir := newUniverse(t)
	sysop := &game.Session{Version: v, GameDir: dir, Caller: game.Caller{Name: "Sysop", Node: 1}}
	where := map[string]int{}
	reps := map[string]rivals.Report{}
	// tracked plays the merchant's own day, noting where the ship is
	// after every step, so the attacker knows where it quit.
	restore := rivals.SetPlanner(func(d rivals.Day) brain.Planner {
		m := brain.Merchant()
		return func(r *agent.Rival) agent.Goal {
			g := m(r)
			if g == nil {
				return nil
			}
			return &tracked{Goal: g, at: func(s int) { where[d.Name] = s }}
		}
	})
	defer restore()
	play := func(name string, p rivals.Persona) {
		rep, err := rivals.PlayDay(context.Background(), rivals.Day{Version: v, GameDir: dir, Name: name,
			Ship: "Hull", Persona: p, Seed: 3, Date: game.GameNow(dir), Logf: t.Logf, Wall: 10 * time.Minute})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		reps[name] = rep
		t.Logf("%s: credits %d ship %s fighters %d stopped %q at %d", name, rep.CreditsAfter, rep.ShipType,
			rep.Fighters, rep.Stopped, where[name])
	}
	careful, reckless := rivals.Presets["careful"], rivals.Presets["reckless"]
	for day := 1; day <= 3; day++ {
		play("Vic Careful", careful)
		play("Vic Reckless", reckless)
		play("Hun One", reckless)
		play("Hun Two", reckless)
		if day == 2 {
			// Both victims saw an armed trader: what sets caution off.
			for _, n := range []string{"Vic Careful", "Vic Reckless"} {
				sighted(t, rivals.MemoryPath(dir, n), game.GameNow(dir).AddDate(0, 0, 1))
			}
		}
		if err := sysop.NextDay(func(string) {}); err != nil {
			t.Fatal(err)
		}
	}
	// The attackers: arm at Sol's class 0 port, go to the victim, fight.
	arms := 400
	attack := func(hunter, victim string) {
		at := where[victim]
		restore := rivals.SetPlanner(func(rivals.Day) brain.Planner {
			return scripted(
				do("move", map[string]any{"sector": 1}),
				do("buy", map[string]any{"items": map[string]any{"fighters": arms}}),
				do("info", nil),
				raw("move", map[string]any{"sector": at}),
				raw("attack", map[string]any{"fighters": "max"}), // the guards, when blocked
				raw("attack", map[string]any{"fighters": "max"}),
				raw("move", map[string]any{"sector": at}),
				do("attack", map[string]any{"who": victim, "fighters": "max"}),
				do("attack", map[string]any{"who": victim, "fighters": "max"}),
				do("attack", map[string]any{"who": victim, "fighters": "max"}),
				do("info", nil),
			)
		})
		defer restore()
		day := rivals.Day{Version: v, GameDir: dir, Name: hunter,
			Ship: "Hull", Seed: 3, Date: game.GameNow(dir), Logf: t.Logf, Wall: 10 * time.Minute}
		if out := os.Getenv("TWMP_RIVALS_TAP"); out != "" { // the attack's events, for a look
			f, err := os.Create(filepath.Join(out, hunter+".jsonl"))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			day.Tap = f
		}
		rep, err := rivals.PlayDay(context.Background(), day)
		t.Logf("%s on %s in %d: kills %d loot %d fighters left %d err %v", hunter, victim, at, rep.Kills, rep.Loot, rep.Fighters, err)
		reps[hunter] = rep
	}
	attack("Hun One", "Vic Reckless")
	attack("Hun Two", "Vic Careful")
	if err := sysop.NextDay(func(string) {}); err != nil {
		t.Fatal(err)
	}
	restore()
	play("Vic Careful", careful)
	play("Vic Reckless", reckless)
	if k := reps["Vic Careful"].KilledBy; k != "" {
		t.Errorf("the careful merchant was destroyed by %s", k)
	}
	if reps["Hun One"].Kills == 0 {
		t.Errorf("the reckless merchant survived: the attacker was too weak to test anything")
	}
}

// sighted plants an armed trader in a rival's memory, seen on date,
func sighted(t *testing.T, path string, date time.Time) {
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	m["others"] = map[string]any{"Hun Two": map[string]any{"sector": 999, "date": date.Format(time.DateOnly),
		"fighters": 1500, "ship_type": "Atomo Ind Merchant Cruiser"}}
	// and it attacked the rival's fighters: a sighting is forgotten
	// once its sector is seen empty, a grudge lasts GrudgeDays.
	m["grudges"] = map[string]any{"Hun Two": map[string]any{"weight": 1, "date": date.Format(time.DateOnly)}}
	b, _ = json.Marshal(m)
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
}

type tracked struct {
	agent.Goal
	at func(int)
}

func (g *tracked) Step(ctx context.Context, r *agent.Rival) (agent.Status, error) {
	st, err := g.Goal.Step(ctx, r)
	g.at(r.W.Here)
	return st, err
}

// scripted is a planner that runs steps once, in order, logging
// failures and going on.
func scripted(steps ...func(context.Context, *agent.Rival) error) brain.Planner {
	used := false
	return func(*agent.Rival) agent.Goal {
		if used {
			return nil
		}
		used = true
		return &script{steps: steps}
	}
}

type script struct {
	steps []func(context.Context, *agent.Rival) error
	i     int
}

func (*script) Name() string { return "script" }

func (s *script) Step(ctx context.Context, r *agent.Rival) (agent.Status, error) {
	if s.i >= len(s.steps) {
		return agent.Done, nil
	}
	s.i++
	if err := s.steps[s.i-1](ctx, r); err != nil {
		r.Logf("step %d: %v", s.i, err)
	}
	return agent.Running, nil
}

func do(action string, args map[string]any) func(context.Context, *agent.Rival) error {
	return func(ctx context.Context, r *agent.Rival) error {
		d, err := r.Do(ctx, action, args)
		if d != nil {
			r.Logf("%s %v: ok %v %s", action, args, d.OK, fmt.Sprint(d.Error))
		}
		return err
	}
}

// raw sends an action past the rival's own caution (agent.Rival.Do
// refuses moves into danger): an attacker means to go there.
func raw(action string, args map[string]any) func(context.Context, *agent.Rival) error {
	return func(ctx context.Context, r *agent.Rival) error {
		d, err := r.D.Do(ctx, action, args)
		if d != nil {
			r.Logf("%s %v: ok %v %s", action, args, d.OK, d.Error)
		}
		return err
	}
}
