package tw103d

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/mrdon/twvault/internal/events"
)

// num reads a JSON number field.
func num(m map[string]any, k string) int {
	f, _ := m[k].(float64)
	return int(f)
}

func path(m map[string]any) []int {
	var out []int
	vs, _ := m["path"].([]any)
	for _, v := range vs {
		out = append(out, int(v.(float64)))
	}
	return out
}

func wantOK(t *testing.T, what string, d map[string]any) {
	t.Helper()
	if d["ok"] != true {
		t.Fatalf("%s: %v", what, d)
	}
}

// Named actions played on a new trader in a new 1.03d universe: plot,
// move next door and by autopilot, deploy fighters, buy at a port
// (haggling "best"), land on Terra and lift off, and the failures a
// helper must expect.
func TestActions103d(t *testing.T) {
	p := newPlay(t, "Tester")

	// A new trader starts at Sol with 300 credits: a shield point is
	// 180 or so.
	d := p.do("buy", map[string]any{"items": map[string]any{"shields": 1}})
	if bought, _ := d["bought"].([]any); d["ok"] != true || len(bought) != 1 {
		t.Fatalf("buy at Sol: %v", d)
	}
	if p.prompt.Kind != events.PromptCommand {
		t.Errorf("buy ended at a %s prompt", p.prompt.Kind)
	}

	d = p.do("plot", map[string]any{"to": 500})
	wantOK(t, "plot", d)
	course := path(d)
	if len(course) < 3 || course[0] != 1 || course[len(course)-1] != 500 {
		t.Fatalf("plot path = %v", course)
	}
	if p.prompt.Kind != events.PromptCommand {
		t.Errorf("plot ended at a %s prompt", p.prompt.Kind)
	}

	d = p.do("move", map[string]any{"sector": course[1]})
	wantOK(t, "move next door", d)
	if num(d, "sector") != course[1] {
		t.Errorf("moved to %v, want %d", d["sector"], course[1])
	}

	// A two-hop course leaves 500 next door: that move is a plain warp,
	// and only the autopilot reports a path (docs/events.md).
	d = p.do("move", map[string]any{"sector": 500})
	wantOK(t, "move by autopilot", d)
	if num(d, "sector") != 500 {
		t.Errorf("moved to %v, want 500", d["sector"])
	}
	if len(course) > 3 && !slices.Equal(path(d), course[1:]) {
		t.Errorf("autopilot = %v, want path %v", d, course[1:])
	}

	// Fighters are shot down in Federation space; 500 is outside it
	// unless the StarDock is there.
	if p.sectors[500].Cluster == "The Federation" {
		t.Logf("sector 500 is in Federation space; deploy untested there")
	} else {
		wantOK(t, "deploy", p.do("deploy", map[string]any{"item": "fighters", "count": 5, "mode": "toll"}))
	}

	d = p.do("land", nil)
	if d["ok"] != false || (d["reason"] != events.ReasonNoPlanet && len(p.sectors[500].Planets) == 0) {
		t.Errorf("land with no planet: %v", d)
	}

	// The nearest port on the way back that sells something.
	port, product := 0, ""
	for _, s := range slices.Backward(course) {
		sec := p.sectors[s]
		if sec == nil || sec.Port == nil || len(sec.Port.Trade) != 3 {
			continue
		}
		if i := slices.Index([]byte(sec.Port.Trade), 'S'); i >= 0 {
			port, product = s, products[i]
			break
		}
	}
	if port == 0 {
		t.Logf("no port selling on the course %v; trade untested", course)
	} else {
		wantOK(t, "move to port", p.do("move", map[string]any{"sector": port}))
		d = p.do("trade", map[string]any{"buy": map[string]any{product: "max"}, "haggle": "best"})
		if d["ok"] != true {
			// With the haggling: how it went depends on the universe.
			p.fatal(fmt.Sprint("trade: ", d))
		}
		tr, _ := d["trades"].([]any)
		if len(tr) != 1 || tr[0].(map[string]any)["product"] != product || tr[0].(map[string]any)["side"] != "buy" {
			t.Errorf("trades = %v, want a buy of %s", d["trades"], product)
		}

		// A new trader's port menu has no Rob; one with experience is
		// often caught. Either way the action ends at the command prompt.
		d = p.do("steal", map[string]any{"product": product, "count": "max"})
		if d["ok"] != true && d["reason"] != events.ReasonBusted && d["reason"] != events.ReasonRefused {
			t.Errorf("steal: %v", d)
		}
		d = p.do("rob", map[string]any{"credits": "max"})
		if d["ok"] != true && d["reason"] != events.ReasonBusted && d["reason"] != events.ReasonRefused {
			t.Errorf("rob: %v", d)
		}
		if p.prompt.Kind != events.PromptCommand {
			t.Errorf("rob ended at a %s prompt", p.prompt.Kind)
		}
	}

	wantOK(t, "move home", p.do("move", map[string]any{"sector": 1}))
	// Sol is class 0: no trading.
	if d = p.do("trade", map[string]any{"sell": map[string]any{"fuel_ore": "all"}}); d["reason"] != events.ReasonNoPort {
		t.Errorf("trade at Sol: %v", d)
	}
	// Left at the computer: a scan asked to fail says so at once; asked
	// to escape, it gets out and scans.
	p.send("c")
	d = p.do("scan", map[string]any{"elsewhere": "fail"})
	if d["reason"] != events.ReasonWrongPrompt || !strings.Contains(fmt.Sprint(d["error"]), "computer") {
		t.Errorf("scan at the computer: %v", d)
	}
	d = p.do("scan", map[string]any{"elsewhere": "escape"})
	if d["ok"] != true && d["reason"] != events.ReasonRefused {
		t.Errorf("scan after escape: %v", d)
	}
	if p.prompt.Kind != events.PromptCommand {
		t.Errorf("scan ended at a %s prompt", p.prompt.Kind)
	}

	wantOK(t, "land on Terra", p.do("land", nil))
	wantOK(t, "liftoff", p.do("liftoff", nil))
	wantOK(t, "land on Terra again", p.do("land", nil))
	// Colonists, if the trading left a hold empty. Terra lifts off
	// either way: with no empty hold too (TestReplayTerraNoHolds), so a
	// liftoff after a refusal would wait for a prompt that never comes.
	d = p.do("planet", map[string]any{"take": map[string]any{"colonists": 1}})
	switch {
	case d["ok"] == true:
		if mv, _ := d["moved"].([]any); len(mv) != 1 {
			t.Errorf("colonists: %v", d)
		}
	case d["reason"] != events.ReasonRefused:
		t.Errorf("colonists: %v", d)
	}
	if p.prompt.Kind != events.PromptCommand {
		t.Errorf("leaving Terra ended at a %s prompt", p.prompt.Kind)
	}

	// At Sol the Federation shoots deployed fighters down.
	d = p.do("deploy", map[string]any{"item": "fighters", "count": 5})
	if d["ok"] != false || d["reason"] != events.ReasonRefused || !strings.Contains(fmt.Sprint(d["error"]), "Federation space") {
		t.Errorf("deploy at Sol: %v", d)
	}
}
