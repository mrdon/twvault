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
