package assist_test

import (
	"strings"
	"testing"

	"github.com/mrdon/twvault/twmp/internal/assist"
)

// Sol's port (class 0) trades nothing but sells holds: Buy gear flies
// there and buys them, at Sol itself without moving.
func TestBuyGearAtSol(t *testing.T) {
	c := play(t, &memStore{}, func(g *fakeGame) {
		g.shown = map[int]map[string]any{3: {"port": map[string]any{"name": "Sol", "class": 0}}}
		g.pre = func(g *fakeGame, action string, args, done map[string]any) ([]map[string]any, bool) {
			if action != "buy" {
				return nil, false
			}
			if g.here != 3 {
				done["ok"], done["reason"] = false, "no_port"
				return nil, true
			}
			done["bought"] = []map[string]any{{"item": "holds", "count": 30}}
			return nil, true
		}
	})
	c.run(t, "G", "3") // see Sol first
	c.run(t, "G", "1")
	v := c.ready(t)
	it, ok := item(v, assist.SectionCommands, "buygear")
	if !ok || it.Detail != "at Sol (3), 2 hops" {
		t.Fatalf("item %+v", it)
	}
	c.g.forget()
	if v := c.runID(t, "buygear", "holds", "30", "0"); !strings.HasPrefix(v.Note, "Bought 30 holds") {
		t.Fatalf("note %q", v.Note)
	}
	wantCommands(t, c.g, `plot {"to":3}`, `move {"sector":2}`, `move {"sector":3}`, `buy {"items":{"holds":30}}`, `info {}`)

	// At Sol already: no moving.
	c.g.forget()
	if v := c.runID(t, "buygear", "fighters", "5", "0"); !strings.HasPrefix(v.Note, "Bought 30 fighters") {
		t.Fatalf("note %q", v.Note)
	}
	wantCommands(t, c.g, `buy {"items":{"fighters":5}}`, `info {}`)
}
