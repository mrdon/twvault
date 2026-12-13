package goals

import (
	"context"
	"testing"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/world"
)

// Terra drained by the rivals before it (TW Kelvin, December 2026):
// the planet action is refused, and a trip that counted that as a
// failure landed again and again until the day gave up ("too many
// failures"). Terra refills only overnight: the trip ends, and no other
// goes today.
func TestColonizeTerraEmpty(t *testing.T) {
	w := world.New()
	holds, empty, sector, turns := 70, 69, 1, 1288
	w.Status.Holds, w.Status.HoldsEmpty, w.Status.Sector, w.Status.Turns = &holds, &empty, &sector, &turns
	w.Here = 1
	// Joe Prime as Trader Joe's landing showed it.
	pl := &world.Planet{Number: 8, Sector: 586, Name: "Joe Prime",
		Colonists: [3]int{109, 136, 302}, Daily: [3]int{36, 19, 23}}
	w.Estate.Planets = []*world.Planet{pl}
	p := agent.Presets["merchant"]
	if WantColonize(w, p) == nil {
		t.Fatal("no colonist trip wanted to begin with")
	}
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
}
