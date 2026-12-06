package assist_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/assist"
)

// A pair trade that starts with a full load of what this port sells
// sails to where it sells instead of docking for nothing.
func TestPairTradeStartsLoaded(t *testing.T) {
	for _, tc := range []struct {
		name    string
		here    int
		load    string
		to      string
		dockFar string
	}{
		{"at the port it was bought", 3, "equipment", `move {"sector":2}`,
			`trade {"haggle":"best","sell":{"equipment":"all"}}`},
		{"at a port that doesn't buy it", 2, "fuel_ore", `move {"sector":3}`,
			`trade {"haggle":"best","sell":{"fuel_ore":"all"}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := play(t, &memStore{}, func(g *fakeGame) { g.here, g.cargo[tc.load] = tc.here, holds })
			c.g.reveal(2, 3)
			c.v.until(t, "pair known", func(v assist.View) bool { return len(section(t, v, assist.SectionPairs)) == 1 })
			if v := c.run(t, "1", "1"); !strings.HasPrefix(v.Note, "Done. 1 of 1 rounds") || v.NoteKind != assist.NoteDone {
				t.Fatalf("note %q (%s)", v.Note, v.NoteKind)
			}
			wantCommands(t, c.g, tc.to, tc.dockFar)
		})
	}
}

// A reserve at or above the turns left stops an errand before it
// starts: a failure the player must see. Hit after some steps, it is
// the errand done as asked.
func TestReserveBeforeAnything(t *testing.T) {
	c := play(t, &memStore{}, func(g *fakeGame) { g.turns = 40 })
	v := c.run(t, "X", "5", "50")
	if v.Note != "Keeping 50 turns; 40 left." || v.NoteKind != assist.NoteFailed {
		t.Fatalf("note %q (%s)", v.Note, v.NoteKind)
	}
	wantCommands(t, c.g)
	if v := c.run(t, "X", "5", "38"); !strings.HasPrefix(v.Note, "Stopped: keeping 38 turns (38 left).") || v.NoteKind != assist.NoteDone {
		t.Fatalf("note %q (%s)", v.Note, v.NoteKind)
	}
}

// A port in two pairs offers both from here, nearest other end first.
func TestPortInTwoPairs(t *testing.T) {
	c := play(t, &memStore{}, func(g *fakeGame) {
		g.here = 2
		g.warps[2], g.warps[5] = []int{1, 3, 5}, []int{2}
		g.trade[5] = "BSS"
	})
	c.g.reveal(3, 5)
	v := c.v.until(t, "two pairs", func(v assist.View) bool { return len(section(t, v, assist.SectionPairs)) == 2 })
	here := section(t, v, assist.SectionHere)
	if !slices.Contains(here, "Pair trade from here: 3 ⇄ 2") || !slices.Contains(here, "Pair trade from here: 5 ⇄ 2") ||
		slices.Index(here, "Pair trade from here: 3 ⇄ 2") > slices.Index(here, "Pair trade from here: 5 ⇄ 2") {
		t.Fatalf("here %q", here)
	}
}

// Moving into mines or attacking fighters succeeds, with only a notice
// (shapes from twtext's 103d_hostile.want): the errand stops there and
// says why, rather than walk on losing fighters.
func TestStopsWhenHurt(t *testing.T) {
	attacked := map[string]any{"type": events.TypeNotice, "kind": "attacked", "count": 328, "sector": 2, "who": "Alice",
		"text": "Fighter Attack!\nCombat computer reports damages of 328 battle points!\n328 K3-A Fighters destroyed by the attack!"}
	c := play(t, &memStore{}, func(g *fakeGame) { g.arrive = map[int][]map[string]any{2: {attacked}} })
	v := c.run(t, "X", "5")
	if v.Note != "Stopped: fighters attacked the ship in sector 2 (328 fighters lost). Explored 1." || v.NoteKind != assist.NoteFailed {
		t.Fatalf("note %q (%s)", v.Note, v.NoteKind)
	}
	wantCommands(t, c.g, `move {"sector":2}`)

	mines := map[string]any{"type": events.TypeNotice, "kind": "mine_hit", "count": 5, "sector": 3,
		"text": "5 space mine(s) detonate near you!"}
	c.g.mu.Lock()
	c.g.arrive[3] = []map[string]any{mines}
	c.g.mu.Unlock()
	if v := c.run(t, "G", "3"); v.Note != "Stopped: 5 mines went off against the ship in sector 3." || v.NoteKind != assist.NoteFailed {
		t.Fatalf("note %q (%s)", v.Note, v.NoteKind)
	}
}

// Again is left out when it would go where the ship already is.
func TestNoAgainToHere(t *testing.T) {
	c := play(t, &memStore{})
	v := c.run(t, "G", "2")
	for _, l := range section(t, v, assist.SectionHere) {
		if strings.HasPrefix(l, "Again") {
			t.Fatalf("offered %q at 2", l)
		}
	}
	c.run(t, "G", "3")
	c.run(t, "G", "1")
	c.run(t, "G", "3")
	if l := section(t, c.ready(t), assist.SectionHere); slices.Contains(l, "Again: Go to 3") {
		t.Fatalf("offered at 3: %q", l)
	}
}
