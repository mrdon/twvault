package assist

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/world"
)

// dryWarps is a small known map: 1 (the StarDock) - 2 - 3 - 5, and the
// long way 1 - 4 - 6 - 7 - 5; 5 leads on to 8, never displayed.
var dryWarps = map[int][]int{1: {2, 4}, 2: {1, 3}, 3: {2, 5}, 4: {1, 6}, 6: {4, 7}, 7: {6, 5}, 5: {3, 7, 8}}

// dryHelper is a helper whose notebook holds dryWarps, ports at 2
// (SBB) and 3 (BSS), with the ship at here: 100 turns, 10,000 credits,
// 20 empty holds.
func dryHelper(t *testing.T, here int) *helper {
	t.Helper()
	h := &helper{w: plainWorld(), self: world.New(), prompt: events.PromptCommand, start: true}
	ports := map[int]map[string]any{
		1: {"name": "Stargate Alpha I", "class": 9},
		2: {"name": "Two", "class": 1, "trade": "SBB"},
		3: {"name": "Three", "class": 2, "trade": "BSS"},
	}
	for s, ws := range dryWarps {
		sec := map[string]any{"type": events.TypeSector, "sector": s, "warps": ws}
		if p := ports[s]; p != nil {
			sec["port"] = p
		}
		applyEv(t, h, sec)
	}
	applyEv(t, h, map[string]any{"type": events.TypeStatus, "sector": here, "turns": 100, "credits": 10000,
		"holds": 20, "holds_empty": 20, "cargo": map[string]any{"fuel_ore": 0, "organics": 0, "equipment": 0},
		"gear": map[string]any{"scanner": "density"}})
	return h
}

func applyEv(t *testing.T, h *helper, ev map[string]any) {
	t.Helper()
	b, err := json.Marshal(ev)
	if err != nil {
		t.Fatal(err)
	}
	h.w.Apply(ev["type"].(string), b)
	if ev["type"] == events.TypeStatus {
		h.self.Apply(events.TypeStatus, b)
	}
}

func script(t *testing.T, body string) *Script {
	t.Helper()
	sc, err := ParseScript("meta = {\"name\": \"Test\"}\ndef main(a):\n" + body)
	if err != nil {
		t.Fatal(err)
	}
	return sc
}

// kinds is the beats' kinds, in order.
func kinds(sc *Scene) string {
	var out []string
	for _, b := range sc.Beats {
		out = append(out, b.T)
	}
	return strings.Join(out, " ")
}

func TestDryRun(t *testing.T) {
	for _, c := range []struct {
		name  string
		here  int
		setup func(h *helper)
		body  string
		check func(t *testing.T, sc *Scene)
	}{{
		name:  "a move round a mined sector",
		here:  1,
		setup: func(h *helper) { h.nb.Hazards = map[int]hazard{3: {Why: "mine_hit"}} },
		body:  "    for s in path_to(5)[1:]:\n        move(s)\n",
		check: func(t *testing.T, sc *Scene) {
			if got := kinds(sc); got != "avoid move end" {
				t.Fatalf("beats %s", got)
			}
			av, mv := sc.Beats[0], sc.Beats[1]
			if av.At != 3 || av.Why != "hit by mines there" || !slices.Equal(av.Instead, []int{1, 4, 6, 7, 5}) {
				t.Fatalf("avoid %+v", av)
			}
			if !slices.Equal(mv.Path, []int{1, 4, 6, 7, 5}) || mv.Turns != 4 {
				t.Fatalf("move %+v", mv)
			}
			if sc.Steps[0].Text != "Fly to 5, around 3 (4 turns)" || !slices.Equal(sc.Steps[0].Beats, []int{0, 1}) {
				t.Fatalf("steps %+v", sc.Steps)
			}
			three := sc.World.Sectors[slices.IndexFunc(sc.World.Sectors, func(s SceneSector) bool { return s.S == 3 })]
			if three.Hazard != "mines" || three.Port != "BSS" {
				t.Fatalf("sector 3 %+v", three)
			}
		},
	}, {
		name: "go to the StarDock and buy a scanner",
		here: 3,
		setup: func(h *helper) {
			h.w.Prices = map[string]int{"density_scanner": 2000}
			h.self.Status.Gear.Scanner = "" // none aboard, so buy sends it
		},
		body: "    goto(stardock())\n    buy({\"density_scanner\": 1})\n",
		check: func(t *testing.T, sc *Scene) {
			if got := kinds(sc); got != "move buy end" {
				t.Fatalf("beats %s", got)
			}
			if sc.Beats[1].Label != "density scanner, 2,000 cr" || sc.Beats[1].Estimate {
				t.Fatalf("buy %+v", sc.Beats[1])
			}
			want := []string{"Fly to 1 (2 turns)", "Buy at StarDock (1): density scanner, 2,000 cr", "Ends: Test: done. 2 actions (2 turns)"}
			if got := stepTexts(sc); !slices.Equal(got, want) {
				t.Fatalf("steps %q", got)
			}
		},
	}, {
		name: "buy holds at a class 0 port (Sol)",
		here: 6,
		setup: func(h *helper) {
			applyEv(t, h, map[string]any{"type": events.TypeSector, "sector": 7, "warps": []int{6, 5},
				"port": map[string]any{"name": "Sol", "class": 0}})
			h.w.Here = 6
			h.w.Prices = map[string]int{"holds": 300}
		},
		body: "    s = gear_shop()\n    if not sector(s).port.shop or sector(s).port.kind != 0:\n        stop(\"no\")\n    goto(s)\n    buy({\"holds\": 3})\n",
		check: func(t *testing.T, sc *Scene) {
			if got := kinds(sc); got != "move buy end" {
				t.Fatalf("beats %s %+v", got, sc.Beats)
			}
			if sc.Beats[1].Label != "3 holds, 900 cr" || sc.Fails != "" {
				t.Fatalf("buy %+v fails %q", sc.Beats[1], sc.Fails)
			}
		},
	}, {
		name: "a buy where nothing is sold fails, said up front",
		here: 6,
		body: "    r = buy({\"holds\": 3})\n    if not r.ok:\n        stop(\"Buy failed: \" + r.error, kind = \"failed\")\n",
		check: func(t *testing.T, sc *Scene) {
			if !strings.HasPrefix(sc.Fails, "Buy failed: ") {
				t.Fatalf("fails %q beats %+v", sc.Fails, sc.Beats)
			}
		},
	}, {
		name: "an explore that meets fog",
		here: 5,
		body: "    explore(3)\n    move(1)\n",
		check: func(t *testing.T, sc *Scene) {
			// Past 8 the run goes on into placeholders, then one warp
			// back the way it came.
			if got := kinds(sc); got != "move explore scan move explore scan move explore move end" {
				t.Fatalf("beats %s", got)
			}
			if b := sc.Beats[1]; b.At != 8 || b.Guess || !strings.Contains(b.Label, "guess") {
				t.Fatalf("explore %+v", b)
			}
			if b := sc.Beats[8]; !b.Guess || !slices.Equal(b.Path, []int{-2, -1}) {
				t.Fatalf("back %+v", b)
			}
			if !strings.Contains(sc.Unknown, "placeholders") || !strings.Contains(sc.Unknown, "way in") {
				t.Fatalf("unknown %q", sc.Unknown)
			}
			want := []string{"Fly to 8 (1 turn)", "Explore 8: the map ends here; past it is a guess",
				"Explore ~2 unknown sectors past the map, scanning ahead (illustrative)",
				"Fly back the way it came (1 turn, assumed)", "Ends: Test: done. 2 actions (4 turns)"}
			if got := stepTexts(sc); !slices.Equal(got, want) {
				t.Fatalf("steps %q", got)
			}
			eight := sc.World.Sectors[slices.IndexFunc(sc.World.Sectors, func(s SceneSector) bool { return s.S == 8 })]
			if !eight.Fog || eight.Explored || eight.Port != "" {
				t.Fatalf("sector 8 %+v", eight)
			}
		},
	}, {
		name: "a trading loop folds",
		here: 2,
		body: "    for i in range(6):\n        move(2)\n        trade(buy = \"fuel_ore\")\n        move(3)\n        trade(sell = \"fuel_ore\")\n",
		check: func(t *testing.T, sc *Scene) {
			if got := kinds(sc); got != "trade move trade move loop trade move trade end" {
				t.Fatalf("beats %s", got)
			}
			l := sc.Beats[4]
			if *l.From != 0 || *l.To != 3 || l.Times < 5 {
				t.Fatalf("loop %+v", l)
			}
			if b := sc.Beats[0]; !b.Estimate || !strings.HasPrefix(b.Label, "buy 20 Fuel Ore ~") {
				t.Fatalf("trade %+v", b)
			}
			if !strings.HasPrefix(sc.Steps[4].Text, "Repeat steps 1-4, x ") {
				t.Fatalf("steps %q", stepTexts(sc))
			}
		},
	}, {
		name: "a loop past the cap",
		here: 2,
		body: "    while True:\n        scan()\n",
		check: func(t *testing.T, sc *Scene) {
			if got := kinds(sc); got != "scan loop end" || !strings.HasSuffix(sc.Beats[1].Label, "+ rounds") {
				t.Fatalf("beats %s %+v", got, sc.Beats)
			}
			if !strings.Contains(sc.Unknown, "past 200 actions") {
				t.Fatalf("unknown %q", sc.Unknown)
			}
		},
	}, {
		name: "a script that errors",
		here: 1,
		body: "    move(2)\n    move(\"home\")\n",
		check: func(t *testing.T, sc *Scene) {
			end := sc.Beats[len(sc.Beats)-1]
			if got := kinds(sc); got != "move end" || end.Kind != NoteFailed || !strings.Contains(end.Label, "line 4") {
				t.Fatalf("beats %s %+v", got, end)
			}
		},
	}, {
		name:  "the turn reserve",
		here:  1,
		setup: func(h *helper) { h.nb.Keep = 99 },
		body:  "    goto(3)\n",
		check: func(t *testing.T, sc *Scene) {
			end := sc.Beats[len(sc.Beats)-1]
			if got := kinds(sc); got != "move end" || !strings.HasPrefix(end.Label, "Stopped: keep 99 turns") {
				t.Fatalf("beats %s %+v", got, end)
			}
		},
	}, {
		name: "a fight is the game's to say",
		here: 1,
		body: "    move(2)\n    attack_port(fighters = 10)\n    move(1)\n",
		check: func(t *testing.T, sc *Scene) {
			if got := kinds(sc); got != "move risk end" || sc.Unknown == "" {
				t.Fatalf("beats %s, unknown %q", got, sc.Unknown)
			}
		},
	}} {
		t.Run(c.name, func(t *testing.T) {
			h := dryHelper(t, c.here)
			if c.setup != nil {
				c.setup(h)
			}
			before, _ := h.notebook()
			start := time.Now()
			sc := h.planScene(script(t, c.body))
			if d := time.Since(start); d > time.Second {
				t.Errorf("took %v", d)
			}
			if after, _ := h.notebook(); string(after) != string(before) || h.w.Here != c.here || h.w.Turns() != 100 {
				t.Fatal("the dry run changed the real notebook or ship")
			}
			if sc.Kind != SceneKindPlan || sc.Here != c.here || sc.ID == "" {
				t.Fatalf("scene %+v", sc)
			}
			c.check(t, sc)
		})
	}
}

// The same draft on the same notebook is the same document.
func TestDryRunStable(t *testing.T) {
	h := dryHelper(t, 1)
	sc := script(t, "    goto(5)\n")
	a, b := h.planScene(sc), h.planScene(sc)
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	if string(ja) != string(jb) {
		t.Fatalf("%s\n%s", ja, jb)
	}
}

func stepTexts(sc *Scene) []string {
	var out []string
	for _, s := range sc.Steps {
		out = append(out, s.Text)
	}
	return out
}
