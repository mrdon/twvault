package goals

import (
	"context"
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/world"
)

// joeInSol is Trader Joe in Sol with 69 empty holds, his planet as his
// landing on it showed it.
func joeInSol(t *testing.T) (*world.World, *world.Planet) {
	w := world.New()
	w.Date = time.Date(2026, 12, 13, 3, 47, 0, 0, time.UTC)
	holds, empty, sector, turns := 70, 69, 1, 1288
	w.Status.Holds, w.Status.HoldsEmpty, w.Status.Sector, w.Status.Turns = &holds, &empty, &sector, &turns
	w.Here = 1
	pl := &world.Planet{Number: 8, Sector: 586, Name: "Joe Prime",
		Colonists: [3]int{109, 136, 302}, Daily: [3]int{36, 19, 23}}
	w.Estate.Planets = []*world.Planet{pl}
	if WantColonize(w, agent.Presets["merchant"]) == nil {
		t.Fatal("no colonist trip wanted to begin with")
	}
	return w, pl
}

// Terra drained by the rivals before it (TW Kelvin, December 2026):
// the planet action is refused, and a trip that counted that as a
// failure landed again and again until the day gave up ("too many
// failures"). Terra refills only overnight: the trip ends, and no other
// goes today.
func TestColonizeTerraEmpty(t *testing.T) {
	w, pl := joeInSol(t)
	p := agent.Presets["merchant"]
	g, r := newShopGame(t, w, func(action string, _ map[string]any) ([]map[string]any, map[string]any) {
		if action == "planet" {
			return nil, map[string]any{"ok": false, "reason": events.ReasonRefused,
				"error": "Terra has no colonists ready to leave"}
		}
		return nil, nil
	})
	r.P = p
	st, err := (&Colonize{Planet: pl}).Step(context.Background(), r)
	if err != nil || st != agent.Done {
		t.Fatalf("step: %v %v, want done with no failure (sent %v)", st, err, g.sent)
	}
	if !w.TerraEmpty || WantColonize(w, p) != nil {
		t.Error("Terra drained, yet another colonist trip is wanted today")
	}
	if len(w.Estate.TerraDry) != 1 {
		t.Errorf("the dry day isn't remembered: %v", w.Estate.TerraDry)
	}
}

// Terra's last 21 colonists, for 69 empty holds: the trip goes on with
// them, and Terra counts as dry for the day.
func TestColonizeTerraLast(t *testing.T) {
	w, pl := joeInSol(t)
	_, r := newShopGame(t, w, func(action string, _ map[string]any) ([]map[string]any, map[string]any) {
		if action == "planet" {
			return nil, map[string]any{"ok": true,
				"moved": []map[string]any{{"product": "colonists", "side": "take", "count": 21}}}
		}
		return nil, nil
	})
	st, err := (&Colonize{Planet: pl}).Step(context.Background(), r)
	if err != nil || st != agent.Running {
		t.Fatalf("step: %v %v, want the trip to go on", st, err)
	}
	if !w.TerraEmpty || len(w.Estate.TerraDry) != 1 {
		t.Errorf("Terra gave its last colonists, yet isn't dry today (%v)", w.Estate.TerraDry)
	}
}

// A thief's jettison at a drained Terra (Pirate Pete's replayed day)
// ends without failing, and isn't wanted again today.
func TestJettisonTerraEmpty(t *testing.T) {
	thief := agent.Presets["thief"]
	w := evilWorld(1200, 20, 50000)
	w.Date = time.Date(2026, 12, 13, 3, 47, 0, 0, time.UTC)
	w.Here = 1
	if !WantJettison(w, thief) {
		t.Fatal("no jettison wanted to begin with")
	}
	_, r := newShopGame(t, w, func(action string, _ map[string]any) ([]map[string]any, map[string]any) {
		if action == "planet" {
			return nil, map[string]any{"ok": false, "reason": events.ReasonRefused,
				"error": "Terra has no colonists ready to leave"}
		}
		return nil, nil
	})
	st, err := (&Jettison{}).Step(context.Background(), r)
	if err != nil || st != agent.Done {
		t.Fatalf("step: %v %v, want done with no failure", st, err)
	}
	if WantJettison(w, thief) {
		t.Error("Terra drained, yet another jettison is wanted today")
	}
}
