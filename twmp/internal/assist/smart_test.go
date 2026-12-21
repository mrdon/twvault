package assist_test

import (
	"strings"
	"testing"

	"github.com/mrdon/twvault/twmp/internal/assist"
	"github.com/mrdon/twvault/twmp/internal/assist/textui"
)

// Smart move scans before each warp and stops, rather than going
// round, when the next sector's density is more than it explains.
func TestSmartMoveStopsAtOddDensity(t *testing.T) {
	c := play(t, &memStore{}, withScanner("density"), outside, func(g *fakeGame) {
		g.mass = map[int]int{13: 5} // a fighter's worth, no port
	})
	v := c.run(t, "M", "14")
	if v.Note != "Stopped in 12: 13 has density 5, 0 expected." || v.NoteKind != assist.NoteStopped || v.Sector != 12 {
		t.Fatalf("note %q (%s) in %d", v.Note, v.NoteKind, v.Sector)
	}
	wantCommands(t, c.g, `plot {"to":14}`, `scan {"kind":"density"}`, `move {"sector":12}`, `scan {"kind":"density"}`)
}

// With nothing odd on the way it arrives, scanning at every sector.
func TestSmartMoveArrives(t *testing.T) {
	c := play(t, &memStore{}, withScanner("density"), outside)
	if v := c.run(t, "M", "14"); v.Note != "Arrived at 14." {
		t.Fatalf("note %q", v.Note)
	}
	wantCommands(t, c.g, `plot {"to":14}`, `scan {"kind":"density"}`, `move {"sector":12}`, `scan {"kind":"density"}`,
		`move {"sector":13}`, `scan {"kind":"density"}`, `move {"sector":14}`)
}

func TestSmartMoveNeedsScanner(t *testing.T) {
	c := play(t, &memStore{}, outside)
	if v := c.run(t, "M", "14"); !strings.Contains(v.Note, "needs a long range scanner") {
		t.Fatalf("note %q", v.Note)
	}
}

// Probe shows only with probes aboard, sends one where it's told, and
// counts what it saw.
func TestProbe(t *testing.T) {
	c := play(t, &memStore{}, outside)
	if _, ok := textui.Pick(c.ready(t), "E"); ok {
		t.Fatal("Probe offered with none aboard")
	}
	c = play(t, &memStore{}, outside, func(g *fakeGame) { g.probes = 2 })
	it, ok := textui.Pick(c.ready(t), "E")
	if !ok || it.Detail != "2 probes aboard" {
		t.Fatalf("probe item %+v", it)
	}
	v := c.run(t, "E", "1", "14")
	if v.Note != "Done. 1 probe sent, 3 sectors seen." {
		t.Fatalf("note %q", v.Note)
	}
	wantCommands(t, c.g, `probe {"sector":14}`)
}

// A suspect on the game's course (likely someone's ship) doesn't stop
// Go to: it goes round by a known route, saying what it skipped
// (Bridge, 2026-12-21). Smart move, which flies up to a suspect, stops
// there, after its scan and before a warp.
func TestSmartMoveStopsAtKnownSuspect(t *testing.T) {
	ring := func(g *fakeGame) {
		g.here = 11
		g.warps = map[int][]int{11: {12}, 12: {11, 13, 15}, 13: {12, 14}, 15: {12, 14}, 14: {13, 15}}
		g.mass = map[int]int{13: 5}
	}
	c := play(t, &memStore{}, withScanner("density"), ring)
	c.g.reveal(11, 12, 13, 14, 15)
	if v := c.run(t, "G", "14"); !strings.HasPrefix(v.Note, "Arrived at 14.") || v.Sector != 14 {
		t.Fatalf("go to: %q in %d", v.Note, v.Sector)
	}
	if cmds := strings.Join(c.g.commands(), "\n"); strings.Contains(cmds, `move {"sector":13}`) || !strings.Contains(cmds, `move {"sector":15}`) {
		t.Fatalf("go to went through the suspect:\n%s", cmds)
	}
	c = play(t, &memStore{}, withScanner("density"), ring)
	c.g.reveal(11, 12, 13, 14, 15)
	c.run(t, "G", "12")
	c.g.forget()
	v := c.run(t, "M", "14")
	if v.Note != "Stopped in 12: 13 has density 5, 0 expected." || v.Sector != 12 {
		t.Fatalf("smart move: %q in %d", v.Note, v.Sector)
	}
	wantCommands(t, c.g, `plot {"to":14}`, `scan {"kind":"density"}`)
}

// A pair seen by holo scan is offered as unsure; once its far port
// shows no warp back the pair trade stops rather than go the long way.
func TestUnsurePairOneWay(t *testing.T) {
	c := play(t, &memStore{}, withScanner("holo"), func(g *fakeGame) {
		g.here = 11
		g.warps = map[int][]int{11: {12}, 12: {13}, 13: {11}}
		g.trade = map[int]string{11: "SBB", 12: "BSS"}
	})
	c.g.mu.Lock()
	holo := c.g.scan("holo")
	c.g.mu.Unlock()
	c.g.waitAfter([]map[string]any{holo}, nil, nil)
	rv := c.v.until(t, "the pair", func(v assist.View) bool { it, _ := textui.Pick(v, "1"); return it.ID != "trade" })
	it, ok := textui.Pick(rv, "1")
	if !ok || it.Label != "Pair ⇄ 12" || !strings.Contains(it.Detail, "warp back unknown") {
		t.Fatalf("pair item %+v", it)
	}
	v := c.run(t, "1", "2")
	if !strings.HasPrefix(v.Note, "Stopped: 11 ⇄ 12 has no warp back.") || v.Sector != 12 {
		t.Fatalf("note %q in %d", v.Note, v.Sector)
	}
}

// Probes after the first pick unseen sectors; with none left to pick it
// stops. One destroyed on the way is counted and said.
func TestProbeDestroyed(t *testing.T) {
	c := play(t, &memStore{}, outside, func(g *fakeGame) { g.probes, g.probeDies = 3, map[int]bool{13: true} })
	v := c.run(t, "E", "2", "14")
	want := "No unknown sectors left to probe. 1 probe sent, 1 sector seen, 1 destroyed on the way. Probe destroyed entering 13."
	if v.Note != want {
		t.Fatalf("note %q", v.Note)
	}
	wantCommands(t, c.g, `probe {"sector":14}`)
}

// The sector the ship just came from, seen up close with nothing there
// to keep out of, doesn't stop Smart move on the way back, however its
// density reads (a ship parked there weighs in).
func TestSmartMoveBackWhereItCameFrom(t *testing.T) {
	c := play(t, &memStore{}, withScanner("density"), outside, func(g *fakeGame) {
		g.mass = map[int]int{11: 40}
	})
	if v := c.run(t, "M", "12"); v.Note != "Arrived at 12." {
		t.Fatalf("there: %q", v.Note)
	}
	c.g.forget()
	if v := c.run(t, "M", "11"); v.Note != "Arrived at 11." {
		t.Fatalf("back: %q", v.Note)
	}
}
