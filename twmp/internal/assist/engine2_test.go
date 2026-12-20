package assist_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/assist"
	"github.com/mrdon/twvault/twmp/internal/assist/textui"
)

// QA (engine 2, high): "Sector 336 ==> 8,601" was let through as a
// port and 17 unseen planets; it was 25 mines and 1,500 Ferrengi
// fighters. No more than two unseen planets are credited.
func TestDensityDeathTrap(t *testing.T) {
	c := play(t, &memStore{}, withScanner("density"), outside, func(g *fakeGame) {
		g.mass = map[int]int{12: 8501} // a port's 100 on top: 8,601
	})
	v := c.run(t, "X", "1")
	want := "Nothing unexplored in reach. Explored 0, skipped 1 suspect. Skipped 12: density 8,601, 1,100 expected."
	if v.Note != want {
		t.Fatalf("note %q", v.Note)
	}
	wantCommands(t, c.g, `scan {"kind":"density"}`)
}

// A port and two planets never seen are still explained.
func TestDensityTwoPlanets(t *testing.T) {
	c := play(t, &memStore{}, withScanner("density"), outside, func(g *fakeGame) {
		g.mass = map[int]int{12: 1001} // and a beacon
	})
	if v := c.run(t, "X", "1"); v.Note != "Explored 1 sector." {
		t.Fatalf("note %q", v.Note)
	}
}

// QA (low): mines then fighters in one move: the note names the mines,
// and the Hazards report must not say only "fighters".
func TestHazardsAgreeWithNote(t *testing.T) {
	c := play(t, &memStore{}, func(g *fakeGame) {
		g.arrive = map[int][]map[string]any{2: {
			{"type": events.TypeNotice, "kind": "mine_hit", "count": 25, "sector": 2},
			{"type": events.TypeNotice, "kind": "attacked", "count": 1500, "sector": 2}}}
	})
	if v := c.run(t, "X", "5", "Yes"); !strings.HasPrefix(v.Note, "Stopped: hit 25 mines in 2.") {
		t.Fatalf("note %q", v.Note)
	}
	if r := rows(t, c.run(t, "Z")); len(r) != 1 || !strings.HasPrefix(r[0], "2\tmines, fighters\t") {
		t.Fatalf("hazards %q", r)
	}
}

// QA (medium): "5" typed at the command prompt, then Explore, sent
// "5M". Typed keys withdraw the errands at once; one run anyway is
// refused; erased, they are back at once, without waiting for the echo
// turn the stream holds back.
func TestTypedAtCommandPrompt(t *testing.T) {
	c := play(t, &memStore{})
	c.ready(t)
	c.quiet()
	c.in <- assist.Input{Typed: true, Keys: "5"}
	v := c.v.until(t, "typing", func(v assist.View) bool {
		_, ok := textui.Section(v, assist.SectionHere)
		return !ok
	})
	if _, ok := textui.Section(v, assist.SectionCommands); ok {
		t.Fatalf("commands offered over a typed 5:\n%s", textui.Menu(v))
	}
	c.in <- assist.Input{Run: "explore", Answers: []string{"Yes", "1"}}
	c.v.until(t, "refused", func(v assist.View) bool { return strings.HasPrefix(v.Note, "Finish your answer") })
	c.in <- assist.Input{Run: "path", Answers: []string{"4"}}
	c.v.until(t, "no plot", func(v assist.View) bool { return strings.HasPrefix(v.Note, "No route to 4;") })
	c.in <- assist.Input{Typed: true, Keys: "\b"}
	c.v.until(t, "erased", func(v assist.View) bool { _, ok := item(v, assist.SectionCommands, "explore"); return ok })
	wantCommands(t, c.g)

	// The echo turn says the same, keys unknown or not.
	c.in <- assist.Input{Typed: true}
	c.v.until(t, "typing", func(v assist.View) bool { _, ok := textui.Section(v, assist.SectionHere); return !ok })
	c.g.typed("5", "Command [TL=00:00:00] (?=Help)? 5")
	c.quiet()
	if _, ok := textui.Section(c.ready(t), assist.SectionHere); ok {
		t.Fatal("errands back with 5 on the line")
	}
	c.g.typed("\b", "Command [TL=00:00:00] (?=Help)?")
	c.v.until(t, "erased", func(v assist.View) bool { _, ok := item(v, assist.SectionCommands, "explore"); return ok })
	wantCommands(t, c.g)
}

// UX: Auto-haggle is back the moment the answer is erased, by the
// typed keys, not EchoTimeout later.
func TestAutoHaggleBackOnErase(t *testing.T) {
	c := play(t, &memStore{})
	at(t, c, 2)
	c.g.mu.Lock()
	c.g.line = "How many holds of Fuel Ore do you want to buy [20]?"
	c.g.mu.Unlock()
	c.g.ask(map[string]any{"step": events.TradeQuantity, "product": "fuel_ore", "side": "buy", "default": 20})
	c.v.until(t, "asked", func(v assist.View) bool { _, ok := item(v, assist.SectionHere, "autohaggle"); return ok })
	c.quiet()
	c.in <- assist.Input{Typed: true, Keys: "4"}
	c.v.until(t, "typing", func(v assist.View) bool { return !v.Ready })
	c.in <- assist.Input{Typed: true, Keys: "\x7f"}
	c.v.until(t, "erased", func(v assist.View) bool { _, ok := item(v, assist.SectionHere, "autohaggle"); return ok })
	wantCommands(t, c.g)
}

// QA (medium): a suspected destination, with a holo scanner aboard, is
// gone to: the way there, then a holo scan from next door, then in.
func TestGoToSuspectWithHolo(t *testing.T) {
	c := play(t, &memStore{}, withScanner("holo"), outside, func(g *fakeGame) {
		g.here = 13
		g.mass = map[int]int{14: 40}
		g.holo = map[int]map[string]any{14: {"traders": []map[string]any{{"name": "Bob", "fighters": 10}}}}
	})
	c.ready(t)
	c.g.reveal(11)
	// A plain arrival is routine; one with more to say is not.
	if v := c.run(t, "G", "11"); v.Note != "Arrived at 11." || !v.NoteRoutine {
		t.Fatalf("note %q, routine %v", v.Note, v.NoteRoutine)
	}
	c.g.forget()
	v := c.run(t, "G", "14")
	if v.Note != "Arrived at 14. Holo 14 (1 turn): clear (density 40, 0 expected)." || v.NoteRoutine {
		t.Fatalf("note %q, routine %v, sent %q", v.Note, v.NoteRoutine, c.g.commands())
	}
	wantCommands(t, c.g, `plot {"to":14}`, `scan {"kind":"density"}`, `move {"sector":12}`, `scan {"kind":"density"}`,
		`move {"sector":13}`, `scan {"kind":"holo"}`, `scan {"kind":"density"}`, `move {"sector":14}`)
}

// QA (low): ties for the nearest buyer go to the lower sector, so the
// detail and the note name the same port.
func TestNearestBuyerTie(t *testing.T) {
	for range 5 {
		c := play(t, &memStore{}, func(g *fakeGame) {
			g.warps = map[int][]int{1: {2}, 2: {1, 3, 5}, 3: {2}, 5: {2}}
			g.trade = map[int]string{2: "SSS", 3: "BBB", 5: "BBB"}
			g.cargo["equipment"] = holds
		})
		c.g.reveal(2, 3, 5)
		c.run(t, "G", "2")
		c.g.forget()
		v := c.v.until(t, "at 2", func(v assist.View) bool { return v.Ready && v.Sector == 2 })
		it, _ := item(v, assist.SectionHere, "trade")
		if it.Detail != "holds full: Equipment not bought; 3 buys, 1 hop" {
			t.Fatalf("detail %q", it.Detail)
		}
		if v := c.runID(t, "trade"); !strings.Contains(v.Note, "3 buys, 1 hop") {
			t.Fatalf("note %q", v.Note)
		}
	}
}

// UX: Explore asks "Go blind?" first, and No ends the questions there.
func TestExploreBlindFirst(t *testing.T) {
	c := play(t, &memStore{}, func(g *fakeGame) { g.gear = true })
	if v := c.run(t, "X", "No"); !strings.HasPrefix(v.Note, "No scanner: answer Yes") {
		t.Fatalf("note %q", v.Note)
	}
	if v := c.run(t, "X", "Yes", "1"); v.Note != "Explored 1 sector." {
		t.Fatalf("note %q", v.Note)
	}
	if v := c.run(t, "X", "1", "Yes"); v.Note != "Explored 1 sector." { // the older order, as Again keeps it
		t.Fatalf("note %q", v.Note)
	}
}

// UX: with Nothing the only thing to buy, Buy isn't asked.
func TestTradeNoBuyQuestion(t *testing.T) {
	c := play(t, &memStore{}, func(g *fakeGame) {
		g.trade[2], g.trade[3], g.cargo["fuel_ore"] = "BBB", "", holds
	})
	c.g.reveal(2)
	c.run(t, "G", "2")
	c.g.forget()
	v := c.v.until(t, "at 2", func(v assist.View) bool { return v.Ready && v.Sector == 2 })
	it, _ := item(v, assist.SectionHere, "trade")
	if it.Detail != "sell Fuel Ore" || len(it.Asks) != 1 || it.Asks[0].Prompt != "Keep turns" {
		t.Fatalf("trade item %+v", it)
	}
	if v := c.runID(t, "trade", "5"); !strings.HasPrefix(v.Note, "Sold 20 Fuel Ore") {
		t.Fatalf("note %q", v.Note)
	}
}

// UX: holds full of what this port sells and the pair partner buys:
// "Trade → N" sails there, sells it, and trades there.
func TestTradeToWithFullHolds(t *testing.T) {
	c := play(t, &memStore{}, func(g *fakeGame) { g.cargo["equipment"] = holds })
	at(t, c, 3)
	v := c.ready(t)
	it, ok := item(v, assist.SectionHere, "tradeto:2")
	if !ok || it.Detail != "Equipment → 2" {
		t.Fatalf("no trip from 3:\n%s", textui.Menu(v))
	}
	v = c.runID(t, "tradeto:2")
	if v.NoteKind != assist.NoteDone || !strings.HasPrefix(v.Note, "At 2: sold 20 Equipment") {
		t.Fatalf("note %q", v.Note)
	}
	if cmds := c.g.commands(); len(cmds) < 2 || cmds[0] != `move {"sector":2}` || !strings.HasPrefix(cmds[1], "trade ") {
		t.Fatalf("sent %q", cmds)
	}
}

// UX: a low pair shows on "Trade → N" before it is pressed.
func TestTradeToLowShown(t *testing.T) {
	three := full()
	three["equipment"] = 250
	c := play(t, &memStore{}, stocked(full(), three), func(g *fakeGame) { g.cargo["fuel_ore"] = 20 })
	pairUp(t, c)
	c.runID(t, "trade", "Nothing")
	c.g.forget()
	it, _ := item(c.ready(t), assist.SectionHere, "tradeto:2")
	if it.Detail != "Equipment → 2 · 3 low (25%)" {
		t.Fatalf("detail %q", it.Detail)
	}
}

// UX: a Go to refused before a warp isn't offered Again.
func TestNoAgainForRefusedGoTo(t *testing.T) {
	c := play(t, &memStore{}, func(g *fakeGame) {
		g.warps = map[int][]int{1: {2, 5}, 2: {1, 4}, 4: {2}, 5: {1}}
		g.arrive = map[int][]map[string]any{2: {{"type": events.TypeNotice, "kind": "mine_hit", "count": 6, "sector": 2}}}
	})
	c.g.reveal(4, 5)
	c.run(t, "G", "2")
	c.run(t, "G", "1")
	c.g.forget()
	if v := c.run(t, "G", "4"); v.Note != "Not going to 4: the game's course runs through 2 (hit by mines there)." {
		t.Fatalf("note %q", v.Note)
	}
	if slices.ContainsFunc(section(t, c.ready(t), assist.SectionHere), func(l string) bool { return strings.HasPrefix(l, "Again") }) {
		t.Fatal("Again offered for a refused Go to")
	}
}
