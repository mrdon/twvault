package assist_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/mrdon/twvault/twmp/internal/assist"
	"github.com/mrdon/twvault/twmp/internal/assist/textui"
)

func wantCommands(t *testing.T, g *fakeGame, want ...string) {
	t.Helper()
	if got := g.commands(); !slices.Equal(got, want) {
		t.Fatalf("commands:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// F2: explore goes to the nearest unexplored sector, one after another.
func TestExplore(t *testing.T) {
	c := play(t, &memStore{})
	if v := c.run(t, "1", "2", "Yes"); v.Note != "Explored 2 sectors." {
		t.Fatalf("note %q", v.Note)
	}
	wantCommands(t, c.g, `move {"sector":2}`, `move {"sector":3}`)

	c.g.reveal(4)
	v := c.v.until(t, "all seen", func(v assist.View) bool { return v.Ready && v.Sector == 3 })
	if it, ok := textui.Pick(v, "1"); ok && it.ID == "explore" {
		t.Fatalf("explore offered with everything seen:\n%s", textui.Menu(v))
	}
}

// F2: a blocked move ends it with where.
func TestExploreBlocked(t *testing.T) {
	c := play(t, &memStore{}, func(g *fakeGame) { g.blockAt = 2 })
	if v := c.run(t, "X", "3", "Yes"); v.Note != "Stopped: blocked in 2." {
		t.Fatalf("note %q", v.Note)
	}
}

// F3: go to sends one move, and refuses a sector that isn't one.
func TestGoTo(t *testing.T) {
	c := play(t, &memStore{})
	for _, bad := range []string{"four", "0", "1001", ""} {
		if v := c.run(t, "G", bad); v.Note != "Sector number?" {
			t.Fatalf("goto %q: note %q", bad, v.Note)
		}
	}
	wantCommands(t, c.g)
	if v := c.run(t, "G", "4"); v.Note != "Arrived at 4." {
		t.Fatalf("note %q", v.Note)
	}
	// No route known: the computer plots one (no turns), then a warp
	// at a time.
	wantCommands(t, c.g, `plot {"to":4}`, `move {"sector":2}`, `move {"sector":3}`, `move {"sector":4}`)
}

// F5: the pair is offered from here only at its ports; a round is a
// sale at the far port.
func TestPairTrade(t *testing.T) {
	c := play(t, &memStore{})
	c.g.reveal(2, 3)
	v := c.v.until(t, "pair known", func(v assist.View) bool { return len(section(t, v, assist.SectionPairs)) == 1 })
	for _, l := range section(t, v, assist.SectionHere) {
		if strings.HasPrefix(l, "Pair ⇄") {
			t.Fatalf("pair offered at 1: %q", l)
		}
	}
	c.run(t, "G", "2")
	c.g.forget()
	v = c.ready(t)
	if it, _ := textui.Pick(v, "1"); it.Label != "Pair ⇄ 3" {
		t.Fatalf("not offered at 2:\n%s", textui.Menu(v))
	}
	if v := c.run(t, "1", "2"); !strings.HasPrefix(v.Note, "Done. 2 of 2 rounds") {
		t.Fatalf("note %q", v.Note)
	}
	wantCommands(t, c.g,
		`trade {"buy":{"fuel_ore":"max"},"haggle":"best"}`, `move {"sector":3}`,
		`trade {"buy":{"equipment":"max"},"haggle":"best","sell":{"fuel_ore":"all"}}`, `move {"sector":2}`,
		`trade {"buy":{"fuel_ore":"max"},"haggle":"best","sell":{"equipment":"all"}}`, `move {"sector":3}`,
		`trade {"haggle":"best","sell":{"fuel_ore":"all"}}`)

	c.g.mu.Lock()
	c.g.dead[2] = true
	c.g.mu.Unlock()
	if v := c.run(t, "1", "2"); !strings.HasPrefix(v.Note, "Stopped: 2 traded nothing.") {
		t.Fatalf("note %q", v.Note)
	}
}

// F6: Again repeats the last errand with its answers, and says when
// what it names is gone.
func TestAgain(t *testing.T) {
	c := play(t, &memStore{})
	c.run(t, "X", "2", "Yes")
	c.g.forget()
	v := c.ready(t)
	if l := section(t, v, assist.SectionHere); !slices.Contains(l, "Again: Explore 2 sectors") {
		t.Fatalf("no Again:\n%s", textui.Menu(v))
	}
	if v := c.runID(t, "again"); v.Note != "Nothing unexplored in reach. Explored 1." {
		t.Fatalf("note %q", v.Note)
	}
	if got := c.g.commands(); len(got) == 0 || got[0] != `move {"sector":4}` {
		t.Fatalf("again sent %q", got)
	}

	// A pair, then the port changes what it trades.
	c.run(t, "A", "1")
	c.g.mu.Lock()
	c.g.trade[2], c.g.trade[3] = "SSS", "SSS"
	c.g.mu.Unlock()
	c.g.reveal(2, 3)
	c.v.until(t, "pair gone", func(v assist.View) bool { return len(section(t, v, assist.SectionPairs)) == 0 })
	if v := c.runID(t, "again"); v.Note != "3 and 2 are no longer a pair you know." {
		t.Fatalf("note %q", v.Note)
	}
}

// F8: the reserve stops an errand before the step that would cross
// it, never sending it, and is remembered.
func TestTurnReserve(t *testing.T) {
	store := &memStore{}
	// 14 turns: buy, sail, sell; then a load is bought only with turns
	// to sail it over and sell it (3) above the 10 kept: 11 left isn't.
	c := play(t, store, func(g *fakeGame) { g.here, g.turns = 2, 14 })
	c.g.reveal(3)
	c.v.until(t, "pair known", func(v assist.View) bool { return len(section(t, v, assist.SectionPairs)) == 1 })
	v := c.run(t, "1", "", "", "10")
	if !strings.HasPrefix(v.Note, "Stopped: keep 10 turns, 11 left. 1 of 30 rounds") || v.NoteKind != assist.NoteDone {
		t.Fatalf("note %q", v.Note)
	}
	wantCommands(t, c.g, `trade {"buy":{"fuel_ore":"max"},"haggle":"best"}`, `move {"sector":3}`,
		`trade {"haggle":"best","sell":{"fuel_ore":"all"}}`)
	if v.Settings.Keep != 10 {
		t.Fatalf("keep not remembered: %+v", v.Settings)
	}
	c.hangUp(t)

	next := play(t, store, func(g *fakeGame) { g.turns = 2 })
	if it, _ := textui.Pick(next.ready(t), "X"); it.Asks[len(it.Asks)-1].Default != "10" {
		t.Fatalf("keep default %+v", it.Asks)
	}
	// Keep 0: no reserve, so the game says when the turns run out.
	if v := next.run(t, "X", "5", "Yes", "0"); !strings.HasPrefix(v.Note, "Stopped: out of turns.") {
		t.Fatalf("note %q", v.Note)
	}
}

// F8: progress says what is kept.
func TestReserveProgress(t *testing.T) {
	gate := make(chan struct{})
	c := play(t, &memStore{}, func(g *fakeGame) { g.gate = gate })
	c.in <- assist.Input{Run: "explore", Answers: []string{"2", "Yes", "5"}}
	v := c.v.until(t, "running", func(v assist.View) bool { return v.Running != nil })
	if s := textui.Status(v); s != "Exploring: 0 of 2 sectors. Press Esc to stop." {
		t.Fatalf("status %q", s)
	}
	close(gate)
}

// F9: pair trading haggles as the setting says; experience is noted;
// the setting outlasts the call.
func TestHaggleSetting(t *testing.T) {
	store := &memStore{}
	c := play(t, store, func(g *fakeGame) { g.here, g.exp = 2, 5 })
	c.g.reveal(3)
	c.v.until(t, "pair known", func(v assist.View) bool { return len(section(t, v, assist.SectionPairs)) == 1 })
	if v := c.run(t, "H", "fast"); v.Note != "Haggle best or quick?" {
		t.Fatalf("note %q", v.Note)
	}
	if v := c.run(t, "H", "quick"); v.Settings.Haggle != "quick" {
		t.Fatalf("settings %+v", v.Settings)
	}
	v := c.run(t, "1", "1")
	if !strings.HasSuffix(v.Note, ", +10 exp.") {
		t.Fatalf("note %q", v.Note)
	}
	if got := c.g.commands(); !strings.Contains(got[0], `"haggle":"none"`) {
		t.Fatalf("sent %q", got)
	}
	c.hangUp(t)
	if v := play(t, store).ready(t); v.Settings.Haggle != "quick" {
		t.Fatalf("setting lost: %+v", v.Settings)
	}
}

// The Pairs list keeps only pairs that trade both ways.
func TestPairsListTwoWayOnly(t *testing.T) {
	c := play(t, &memStore{}, func(g *fakeGame) {
		// 3 sells 2 fuel and 2 sells nothing back; 3 and 4 trade both ways.
		g.trade[2], g.trade[3], g.trade[4] = "BBB", "SBB", "BSS"
	})
	c.g.reveal(2, 3, 4)
	v := c.v.until(t, "a pair listed", func(v assist.View) bool { return len(section(t, v, assist.SectionPairs)) > 0 })
	if got := section(t, v, assist.SectionPairs); len(got) != 1 || !strings.Contains(got[0], "3 ⇄ 4") && !strings.Contains(got[0], "4 ⇄ 3") {
		t.Fatalf("pairs %q", got)
	}
}
