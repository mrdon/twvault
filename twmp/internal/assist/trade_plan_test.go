package assist_test

import (
	"testing"

	"github.com/mrdon/twvault/twmp/internal/assist"
	"github.com/mrdon/twvault/twmp/internal/assist/textui"
)

// F14 (QA D1, D5, D6, D9): "Trade here" shows at every trading
// port; when there is nothing it can do, its detail says why, it asks
// nothing, and running it says so and sends nothing (no dock, no turn).
func TestTradeAlwaysOffered(t *testing.T) {
	for _, tc := range []struct {
		name   string
		setup  func(*fakeGame)
		detail string
	}{
		{"full of what it doesn't buy", func(g *fakeGame) {
			g.trade[2], g.cargo["equipment"] = "BBS", holds // class 5: sells equipment
		}, "holds full: Equipment not bought"},
		{"class 8, empty holds", func(g *fakeGame) { g.trade[2] = "BBB" },
			"nothing to sell"},
		{"class 7, full holds", func(g *fakeGame) {
			g.trade[2], g.cargo["organics"] = "SSS", holds
		}, "holds full: Organics not bought"},
		{"6 credits, empty holds", func(g *fakeGame) {
			g.trade[2], g.credits = "BSB", 6 // sells organics only
		}, "6 cr: can't buy"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := play(t, &memStore{}, func(g *fakeGame) { g.trade[3] = "" }, tc.setup)
			c.g.reveal(2)
			c.run(t, "G", "2")
			c.g.forget()
			v := c.v.until(t, "at 2", func(v assist.View) bool { return v.Ready && v.Sector == 2 })
			it, ok := item(v, assist.SectionHere, "trade")
			if !ok || it.Detail != tc.detail || len(it.Asks) != 0 {
				t.Fatalf("trade item %+v\n%s", it, textui.Menu(v))
			}
			if v := c.runID(t, "trade"); v.Note != "Nothing to trade: "+tc.detail+"." || v.NoteKind != assist.NoteFailed {
				t.Fatalf("note %q (%s)", v.Note, v.NoteKind)
			}
			wantCommands(t, c.g)
		})
	}
}

// F14 (QA D9): the default load is one the credits can buy, and an
// answer the credits can't buy is refused before docking.
func TestTradeAffordable(t *testing.T) {
	c := play(t, &memStore{}, func(g *fakeGame) {
		g.trade[2], g.trade[3], g.credits = "SSS", "", 10 // fuel ore at least 5; organics, equipment dearer
	})
	c.g.reveal(2)
	c.run(t, "G", "2")
	c.g.forget()
	v := c.v.until(t, "at 2", func(v assist.View) bool { return v.Ready && v.Sector == 2 })
	it, _ := item(v, assist.SectionHere, "trade")
	if it.Detail != "buy Fuel Ore" || it.Asks[0].Default != "Fuel Ore" || len(it.Asks[0].Choices) != 2 {
		t.Fatalf("trade item %+v", it)
	}
	if v := c.runID(t, "trade", "Equipment"); v.Note != "10 credits won't buy any Equipment here." {
		t.Fatalf("note %q", v.Note)
	}
	wantCommands(t, c.g)
}
