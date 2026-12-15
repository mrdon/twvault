package assist_test

import (
	"strings"
	"testing"

	"github.com/mrdon/twvault/twmp/internal/assist"
	"github.com/mrdon/twvault/twmp/internal/assist/textui"
)

func withScanner(kind string) func(*fakeGame) {
	return func(g *fakeGame) { g.gear, g.scanner = true, kind }
}

// outside is the line 11 - 12 - 13 - 14 out of FedSpace (sectors 1 to
// 10, where nobody may deploy fighters, so density is no threat), the
// ship at 11 and a port at 12.
func outside(g *fakeGame) {
	g.here = 11
	g.warps = map[int][]int{11: {12}, 12: {11, 13}, 13: {12, 14}, 14: {13}}
	g.trade = map[int]string{12: "SBB"}
}

// F16: with a density scanner, every warp comes after a density scan
// from where the ship is (no turns), one per sector arrived in.
func TestScanAhead(t *testing.T) {
	c := play(t, &memStore{}, withScanner("density"))
	v := c.ready(t)
	if it, _ := textui.Pick(v, "X"); len(it.Asks) != 2 || strings.Contains(it.Detail, "no scanner") {
		t.Fatalf("explore with a scanner: %+v", it)
	}
	if v := c.run(t, "X", "2"); v.Note != "Explored 2 sectors." {
		t.Fatalf("note %q", v.Note)
	}
	wantCommands(t, c.g, `scan {"kind":"density"}`, `move {"sector":2}`, `scan {"kind":"density"}`, `move {"sector":3}`)
	if v := c.ready(t); *v.Ship.Turns != 98 {
		t.Fatalf("turns %d: the scans cost turns", *v.Ship.Turns)
	}
}

// F16: a neighbour denser than what is known of it explains is skipped
// for the day: explore takes the clean one, says why, and the Hazards
// report lists it as suspected; the next call remembers it.
func TestDenseNeighbourSkipped(t *testing.T) {
	store := &memStore{}
	c := play(t, store, withScanner("density"), outside, func(g *fakeGame) {
		g.warps[11], g.warps[15] = []int{12, 15}, []int{11}
		g.mass = map[int]int{12: 5} // a port's 100, and a fighter
	})
	v := c.run(t, "X", "1")
	want := "Explored 1 sector, skipped 1 suspect. Skipped 12: density 105, 100 expected."
	if v.Note != want || v.Sector != 15 {
		t.Fatalf("note %q in %d", v.Note, v.Sector)
	}
	wantCommands(t, c.g, `scan {"kind":"density"}`, `move {"sector":15}`)
	r := rows(t, c.run(t, "Z"))
	if len(r) != 1 || !strings.HasPrefix(r[0], "12\tsuspected: density 105, 100 expected\t") {
		t.Fatalf("hazards %q", r)
	}
	c.hangUp(t)
	if !strings.Contains(store.saved(), `"suspects":{"12":{"density":105,"expected":100`) {
		t.Fatalf("suspect not kept: %s", store.saved())
	}
	// Forgetting it lets errands in again.
	next := play(t, store, withScanner("density"), outside)
	if v := next.run(t, "U", "12"); v.Note != "Forgot 12." {
		t.Fatalf("forget: %q", v.Note)
	}
}

// F16: a port's 100 and a planet's 500 in a sector never seen are no
// reason to stay out.
func TestDensityExplained(t *testing.T) {
	c := play(t, &memStore{}, withScanner("density"), outside, func(g *fakeGame) {
		delete(g.trade, 12)
		g.mass = map[int]int{12: 600}
	})
	if v := c.run(t, "X", "1"); v.Note != "Explored 1 sector." {
		t.Fatalf("note %q", v.Note)
	}
}

// F16: with a holo scanner, a holo scan (1 turn) is made only when the
// suspected sector is the only way on; it settles the question.
func TestHoloWhenNeeded(t *testing.T) {
	for _, tc := range []struct {
		name  string
		holo  map[string]any
		note  string
		moved bool
	}{
		{"fighters", map[string]any{"fighters": map[string]any{"count": 20, "owner": "Bob", "mode": "defensive"}},
			"Not going to 13: the game's course runs through 12 (holo scan: 20 fighters). Holo 12 (1 turn): 20 fighters.", false},
		{"a ship", map[string]any{"traders": []map[string]any{{"name": "Bob", "fighters": 10}}},
			"Arrived at 13. Holo 12 (1 turn): clear (density 140, 100 expected).", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := play(t, &memStore{}, withScanner("holo"), outside, func(g *fakeGame) {
				g.mass = map[int]int{12: 40}
				g.holo = map[int]map[string]any{12: tc.holo}
			})
			c.g.reveal(12, 13)
			c.v.until(t, "seen", func(v assist.View) bool { return v.Ready && len(section(t, v, assist.SectionHere)) > 0 })
			c.quiet()
			c.g.forget()
			v := c.run(t, "G", "13")
			if v.Note != tc.note {
				t.Fatalf("note %q", v.Note)
			}
			// The suspect is on the game's course: a holo scan from
			// next door settles it.
			want := []string{`plot {"to":13}`, `scan {"kind":"density"}`, `scan {"kind":"holo"}`}
			if tc.moved {
				want = append(want, `move {"sector":12}`, `scan {"kind":"density"}`, `move {"sector":13}`)
			}
			wantCommands(t, c.g, want...)
		})
	}
}

// F16: no scanner aboard: Explore warns, and goes only when told to go
// blind.
func TestExploreNoScanner(t *testing.T) {
	c := play(t, &memStore{}, func(g *fakeGame) { g.gear = true })
	v := c.ready(t)
	it, _ := textui.Pick(v, "1")
	if it.ID != "explore" || !strings.HasSuffix(it.Detail, "no scanner") ||
		it.Asks[0].Default != "No" || it.Asks[0].Ends[0] != "No" || it.Asks[1].Prompt != "Sectors" {
		t.Fatalf("explore without a scanner: %+v", it)
	}
	if v := c.runID(t, "explore"); !strings.HasPrefix(v.Note, "No scanner: answer Yes") || v.NoteKind != assist.NoteFailed {
		t.Fatalf("note %q", v.Note)
	}
	wantCommands(t, c.g)
	if v := c.runID(t, "explore", "1", "Yes"); v.Note != "Explored 1 sector." {
		t.Fatalf("note %q", v.Note)
	}
	wantCommands(t, c.g, `move {"sector":2}`)
}

// F16: a scan the game refuses while the gear shows a scanner stops
// the errand before any warp. The gear still says, not the refusal:
// once the game scans again, Smart move runs.
func TestScanRefused(t *testing.T) {
	c := play(t, &memStore{}, withScanner("density"), outside, func(g *fakeGame) { g.refuseScan = true })
	v := c.run(t, "X", "3")
	if !strings.HasPrefix(v.Note, "Stopped: scan refused") || v.NoteKind != assist.NoteFailed {
		t.Fatalf("note %q", v.Note)
	}
	wantCommands(t, c.g, `scan {"kind":"density"}`)
	if it, _ := textui.Pick(c.ready(t), "X"); strings.Contains(it.Detail, "no scanner") {
		t.Fatalf("explore after a refused scan: %+v", it)
	}
	c.g.mu.Lock()
	c.g.refuseScan = false
	c.g.mu.Unlock()
	if v := c.run(t, "M", "14"); v.Note != "Arrived at 14." {
		t.Fatalf("smart move after a refused scan: %q", v.Note)
	}
}

// A scan refused while the gear was unknown says there is no scanner,
// until a status shows the gear: here the player buys a holo scanner by
// hand and types I. The helper used to keep saying no scanner (Smart
// move: "it needs a long range scanner") for the rest of the call.
func TestScannerBoughtByHand(t *testing.T) {
	c := play(t, &memStore{}, outside, func(g *fakeGame) { g.gear = false })
	if v := c.run(t, "X", "1"); !strings.HasPrefix(v.Note, "No scanner: answer Yes") {
		t.Fatalf("note %q", v.Note)
	}
	if v := c.run(t, "M", "14"); !strings.Contains(v.Note, "needs a long range scanner") {
		t.Fatalf("smart move with no scanner: %q", v.Note)
	}
	c.g.mu.Lock()
	c.g.gear, c.g.scanner = true, "holo"
	c.g.mu.Unlock()
	c.g.typed("i", "Command [TL=00:00:00] (?=Help)?") // the info display, back at the prompt
	c.v.until(t, "scanner seen", func(v assist.View) bool {
		it, _ := textui.Pick(v, "X")
		return v.Ready && !strings.Contains(it.Detail, "no scanner")
	})
	c.quiet()
	c.g.forget()
	if v := c.run(t, "M", "14"); v.Note != "Arrived at 14." {
		t.Fatalf("smart move after buying a scanner: %q", v.Note)
	}
	wantCommands(t, c.g, `plot {"to":14}`, `scan {"kind":"density"}`, `move {"sector":12}`, `scan {"kind":"density"}`,
		`move {"sector":13}`, `scan {"kind":"density"}`, `move {"sector":14}`)
}

// F16: at the StarDock with no scanner, the helper offers to buy one.
func TestBuyScanner(t *testing.T) {
	c := play(t, &memStore{}, func(g *fakeGame) { g.gear, g.dock = true, 2 })
	if _, ok := item(c.ready(t), assist.SectionHere, "buyscanner"); ok {
		t.Fatal("offered away from the StarDock")
	}
	c.run(t, "G", "2")
	c.g.forget()
	v := c.ready(t)
	if _, ok := item(v, assist.SectionHere, "buyscanner"); !ok {
		t.Fatalf("not offered at the StarDock:\n%s", textui.Menu(v))
	}
	if v := c.runID(t, "buyscanner"); !strings.HasPrefix(v.Note, "Bought a density scanner") {
		t.Fatalf("note %q", v.Note)
	}
	wantCommands(t, c.g, `buy {"items":{"density_scanner":1}}`)
	v = c.v.until(t, "scanner aboard", func(v assist.View) bool { _, ok := item(v, assist.SectionHere, "buyscanner"); return v.Ready && !ok })
}

// F16: pair trade legs scan too, and a scan before a warp never makes
// a port trade twice.
func TestPairTradeScans(t *testing.T) {
	c := play(t, &memStore{}, withScanner("density"), outside, func(g *fakeGame) {
		g.here, g.trade[13] = 12, "BSS"
	})
	c.g.reveal(13)
	c.v.until(t, "pair", func(v assist.View) bool { return len(section(t, v, assist.SectionPairs)) == 1 })
	c.quiet()
	c.g.forget()
	if v := c.runID(t, "pair:12:13", "1"); !strings.HasPrefix(v.Note, "Done. 1 of 1 rounds") {
		t.Fatalf("note %q", v.Note)
	}
	wantCommands(t, c.g, `trade {"buy":{"fuel_ore":"max"},"haggle":"exact"}`, `scan {"kind":"density"}`,
		`move {"sector":13}`, `trade {"haggle":"exact","sell":{"fuel_ore":"all"}}`)
}

// F16: while the ship's gear is unknown (a status without it, as 1.03d's
// first after login), the helper claims no scanner either way: Explore
// neither warns nor asks, and finds out with a density scan.
func TestGearUnknown(t *testing.T) {
	t.Run("scanner aboard", func(t *testing.T) {
		c := play(t, &memStore{}, func(g *fakeGame) { g.gear, g.scanner = false, "density" })
		it, _ := textui.Pick(c.ready(t), "X")
		if len(it.Asks) != 2 || strings.Contains(it.Detail, "scanner") {
			t.Fatalf("explore with the gear unknown: %+v", it)
		}
		if v := c.run(t, "X", "2"); v.Note != "Explored 2 sectors." {
			t.Fatalf("note %q", v.Note)
		}
		wantCommands(t, c.g, `scan {"kind":"density"}`, `move {"sector":2}`, `scan {"kind":"density"}`, `move {"sector":3}`)
	})
	t.Run("none", func(t *testing.T) {
		c := play(t, &memStore{}, func(g *fakeGame) { g.gear = false })
		it, _ := textui.Pick(c.ready(t), "X")
		if len(it.Asks) != 2 || strings.Contains(it.Detail, "scanner") {
			t.Fatalf("explore with the gear unknown: %+v", it)
		}
		// The scan is refused: no scanner, so no warp blind.
		if v := c.run(t, "X", "2"); !strings.HasPrefix(v.Note, "No scanner: answer Yes") || v.NoteKind != assist.NoteFailed {
			t.Fatalf("note %q", v.Note)
		}
		wantCommands(t, c.g, `scan {"kind":"density"}`)
		it, _ = textui.Pick(c.ready(t), "X")
		if len(it.Asks) != 3 || !strings.HasSuffix(it.Detail, "no scanner") {
			t.Fatalf("explore once known: %+v", it)
		}
	})
	t.Run("none, goto finds out and goes on", func(t *testing.T) {
		c := play(t, &memStore{}, func(g *fakeGame) { g.gear = false })
		c.g.reveal(2, 3)
		c.v.until(t, "seen", func(v assist.View) bool { return v.Ready && len(section(t, v, assist.SectionHere)) > 0 })
		c.quiet()
		c.g.forget()
		if v := c.run(t, "G", "2"); v.Note != "Arrived at 2." {
			t.Fatalf("note %q", v.Note)
		}
		wantCommands(t, c.g, `scan {"kind":"density"}`, `move {"sector":2}`)
	})
}

// A sector a holo scan showed fighters in is cleared once the player
// sees it up close with none left (QA: "Not going to 200: the game's
// course runs through 326 (holo scan: 50 fighters)" after the player
// had cleared 326 and put their own fighters there).
func TestHoloSuspectClearedUpClose(t *testing.T) {
	c := play(t, &memStore{}, withScanner("holo"), outside, func(g *fakeGame) {
		g.mass = map[int]int{12: 250}
		g.holo = map[int]map[string]any{12: {"fighters": map[string]any{"count": 50, "owner": "Bob", "mode": "defensive"}}}
	})
	c.g.reveal(12, 13)
	c.v.until(t, "seen", func(v assist.View) bool { return v.Ready && len(section(t, v, assist.SectionHere)) > 0 })
	c.quiet()
	c.g.forget()
	if v := c.run(t, "G", "13"); !strings.HasPrefix(v.Note, "Not going to 13") {
		t.Fatalf("note %q", v.Note)
	}
	// The player goes in, destroys Bob's fighters and leaves 10 of
	// their own: the display shows them.
	c.g.mass[12] = 50
	c.g.shown = map[int]map[string]any{12: {"fighters": map[string]any{"count": 10, "owner": "yours", "mode": "defensive"}}}
	c.g.reveal(12)
	c.quiet()
	c.g.forget()
	if v := c.run(t, "G", "13"); v.Note != "Arrived at 13." {
		t.Fatalf("note %q", v.Note)
	}
}
