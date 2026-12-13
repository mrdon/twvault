package assist_test

import (
	"strings"
	"testing"
	"time"

	"github.com/mrdon/twvault/twmp/internal/assist"
)

// Notes carry their kind, so front ends needn't read the words.
func TestNoteKinds(t *testing.T) {
	c := play(t, &memStore{}, func(g *fakeGame) { g.blockAt = 3 })
	for _, tc := range []struct {
		key     string
		answers []string
		kind    string
	}{
		{"X", []string{"1", "Yes"}, assist.NoteDone},
		{"G", []string{"zero"}, assist.NoteFailed},
		{"X", []string{"3", "Yes"}, assist.NoteFailed}, // blocked at 3
		{"H", []string{"quick"}, assist.NoteDone},
	} {
		if v := c.run(t, tc.key, tc.answers...); v.NoteKind != tc.kind {
			t.Fatalf("%s %q: note %q kind %q, want %q", tc.key, tc.answers, v.Note, v.NoteKind, tc.kind)
		}
	}
	gate := make(chan struct{})
	c.g.mu.Lock()
	c.g.gate = gate
	c.g.mu.Unlock()
	c.in <- assist.Input{Run: "explore", Answers: []string{"5", "Yes"}}
	c.v.until(t, "running", func(v assist.View) bool { return v.Running != nil })
	c.in <- assist.Input{Stop: true}
	c.v.until(t, "stopping", func(v assist.View) bool { return v.Running != nil && v.Running.Stopping })
	close(gate)
	if v := c.v.until(t, "stopped", func(v assist.View) bool { return v.Ready && v.Note != "" }); v.NoteKind != assist.NoteStopped {
		t.Fatalf("note %q kind %q", v.Note, v.NoteKind)
	}
	// A report with no note has no kind.
	if v := c.run(t, "P", "1"); v.NoteKind != "" {
		t.Fatalf("kind %q with note %q", v.NoteKind, v.Note)
	}
}

// A front end that stops taking Views doesn't stall the errand, and a
// Stop sent meanwhile still stops it.
func TestStuckFrontEnd(t *testing.T) {
	c := play(t, &memStore{})
	block := make(chan struct{})
	c.v.mu.Lock()
	c.v.block = block
	c.v.mu.Unlock()
	c.in <- assist.Input{Run: "explore", Answers: []string{"3", "Yes"}}
	deadline := time.Now().Add(5 * time.Second)
	for len(c.g.commands()) < 3 {
		if time.Now().After(deadline) {
			t.Fatalf("stalled with the front end stuck: %q", c.g.commands())
		}
		time.Sleep(10 * time.Millisecond)
	}
	c.v.mu.Lock()
	c.v.block = nil
	c.v.mu.Unlock()
	close(block)
	if v := c.settle(t, 0); v.Note != "Explored 3 sectors." {
		t.Fatalf("note %q", v.Note)
	}
}

// The sidebar's cargo is the status's: 1.03d's status already counts
// the trades that follow it in the stream.
func TestShipCargoNotCountedTwice(t *testing.T) {
	c := play(t, &memStore{}, func(g *fakeGame) { g.here = 3 })
	c.g.reveal(2)
	c.v.until(t, "pair known", func(v assist.View) bool { return len(section(t, v, assist.SectionPairs)) == 1 })
	c.run(t, "1", "1")
	v := c.ready(t)
	if s := v.Ship; s == nil || s.Cargo.FuelOre+s.Cargo.Equipment > holds {
		t.Fatalf("cargo %+v in %d holds", s.Cargo, holds)
	}
}

// A game without the "exact" haggle refuses it: the pair trade goes on
// with "auto".
func TestHaggleFallsBack(t *testing.T) {
	c := play(t, &memStore{}, func(g *fakeGame) { g.here, g.noBest = 2, true })
	c.g.reveal(3)
	c.v.until(t, "pair known", func(v assist.View) bool { return len(section(t, v, assist.SectionPairs)) == 1 })
	if v := c.run(t, "1", "1"); !strings.HasPrefix(v.Note, "Done. 1 of 1 rounds") {
		t.Fatalf("note %q", v.Note)
	}
	got := c.g.commands()
	if !strings.Contains(got[0], `"haggle":"exact"`) || !strings.Contains(got[1], `"haggle":"auto"`) {
		t.Fatalf("sent %q", got)
	}
	for _, s := range got[2:] {
		if strings.Contains(s, `"exact"`) {
			t.Fatalf("tried exact again: %q", got)
		}
	}
}
