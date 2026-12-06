package assist_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/assist"
)

// QA's death, replayed: moving 1 to 2, mines (notices naming no
// sector) destroy the ship and the pod is back in 1. Sector 2, not 1,
// is the hazard; no errand runs again this call; the next call never
// heads for 2 until the player forgets it.
func TestNeverBackToWhereTheShipDied(t *testing.T) {
	store := &memStore{}
	setup := func(g *fakeGame) { g.warps[1], g.warps[5], g.warps[6] = []int{2, 5}, []int{1, 6}, []int{5} }
	c := play(t, store, setup, func(g *fakeGame) { g.deadly = map[int]bool{2: true} })
	v := c.run(t, "X", "1")
	if v.Note != "Your ship was destroyed in sector 2. Explored 0." || v.NoteKind != assist.NoteFailed {
		t.Fatalf("note %q (%s)", v.Note, v.NoteKind)
	}
	if v.Ship == nil || *v.Ship.Sector != 1 {
		t.Fatalf("ship %+v", v.Ship)
	}
	c.g.forget()
	for _, key := range []string{"X", "G"} {
		v := c.run(t, key, "5")
		if v.Note != "Your ship was destroyed: the helper is off until your next call." || v.NoteKind != assist.NoteFailed {
			t.Fatalf("%s: note %q", key, v.Note)
		}
	}
	wantCommands(t, c.g)
	if r := rows(t, c.run(t, "Z")); len(r) != 1 || !strings.HasPrefix(r[0], "2\tship destroyed\t") {
		t.Fatalf("hazards %q", r)
	}
	c.hangUp(t)

	next := play(t, store, setup)
	next.run(t, "X", "3")
	if got := next.g.commands(); slices.Contains(got, `move {"sector":2}`) || len(got) == 0 {
		t.Fatalf("the next call: %q", got)
	}
	if v := next.run(t, "G", "2"); v.Note != "Not going to 2: the ship was hurt there before." {
		t.Fatalf("note %q", v.Note)
	}
	if v := next.run(t, "U", "1"); v.NoteKind != assist.NoteFailed {
		t.Fatalf("forgot a sector that's no hazard: %q", v.Note)
	}
	if v := next.run(t, "U", "2"); v.Note != "Forgot sector 2." {
		t.Fatalf("note %q", v.Note)
	}
	if v := next.run(t, "G", "2"); v.Note != "Arrived at 2." {
		t.Fatalf("note %q", v.Note)
	}
	if v := next.run(t, "Z"); v.Note != "No hazards remembered." {
		t.Fatalf("note %q", v.Note)
	}
}

// Hurt but alive: the sector becomes a hazard too.
func TestHurtSectorAvoided(t *testing.T) {
	c := play(t, &memStore{}, func(g *fakeGame) {
		g.arrive = map[int][]map[string]any{2: {{"type": events.TypeNotice, "kind": "mine_hit", "count": 1234, "sector": 2}}}
	})
	if v := c.run(t, "X", "5"); v.Note != "Stopped: 1,234 mines went off against the ship in sector 2. Explored 1." {
		t.Fatalf("note %q", v.Note)
	}
	// Back at 1 the only way on is through 2.
	c.run(t, "G", "1")
	c.g.forget()
	if v := c.run(t, "X", "5"); !strings.HasPrefix(v.Note, "Nothing unexplored") {
		t.Fatalf("note %q, sent %q", v.Note, c.g.commands())
	}
}

// A port in three pairs offers all three here; at 0 hops the pair says
// "here"; numbers in notes have separators.
func TestPortInThreePairs(t *testing.T) {
	c := play(t, &memStore{}, func(g *fakeGame) {
		g.here, g.turns = 2, 9218
		g.warps[2], g.warps[5], g.warps[6] = []int{1, 3, 5, 6}, []int{2}, []int{2}
		g.trade[5], g.trade[6] = "BSS", "BSS"
	})
	c.g.reveal(3, 5, 6)
	v := c.v.until(t, "three pairs", func(v assist.View) bool { return len(section(t, v, assist.SectionPairs)) == 3 })
	var here []string
	s, _ := sectionOfID(v, assist.SectionHere)
	for _, it := range s.Items {
		if strings.HasPrefix(it.Label, "Pair trade from here") {
			here = append(here, it.Label+" ("+it.Detail+")")
		}
	}
	want := []string{"Pair trade from here: 3 ⇄ 2 (Equipment, Fuel Ore back · here)",
		"Pair trade from here: 5 ⇄ 2 (Equipment, Fuel Ore back · here)",
		"Pair trade from here: 6 ⇄ 2 (Equipment, Fuel Ore back · here)"}
	if !slices.Equal(here, want) {
		t.Fatalf("here %q", here)
	}
	if v := c.run(t, "1", "1", "9218"); v.Note != "Keeping 9,218 turns; 9,218 left." {
		t.Fatalf("note %q", v.Note)
	}
}

// A docking report names no sector: it is the ship's, and dated.
func TestPortReportWithoutSector(t *testing.T) {
	c := play(t, &memStore{}, func(g *fakeGame) { g.here = 3 })
	c.g.wait([]map[string]any{{"type": events.TypePort, "name": "Port", "products": []map[string]any{
		{"product": "fuel_ore", "status": "buying", "amount": 2710, "percent": 100, "on_board": 0},
		{"product": "organics", "status": "selling", "amount": 2610, "percent": 90, "on_board": 0},
		{"product": "equipment", "status": "selling", "amount": 1860, "percent": 80, "on_board": 0}}}}, nil)
	r := rows(t, c.run(t, "R"))
	cells := strings.Split(r[0], "\t")
	if cells[4] != "B 2710 100%" || len(cells[7]) != len("2026-12-06") {
		t.Fatalf("row %q", r[0])
	}
}

func sectionOfID(v assist.View, id string) (assist.Section, bool) {
	for _, s := range v.Sections {
		if s.ID == id {
			return s, true
		}
	}
	return assist.Section{}, false
}

// The game declines a move into a sector it marks to avoid (the pair's
// own port here): the errand stops, and the pair is listed as avoided,
// not offered.
func TestAvoidedSector(t *testing.T) {
	c := play(t, &memStore{}, func(g *fakeGame) { g.here, g.avoid = 2, map[int]bool{3: true} })
	c.g.reveal(3)
	c.v.until(t, "pair known", func(v assist.View) bool { return len(section(t, v, assist.SectionPairs)) == 1 })
	v := c.run(t, "1", "2")
	if !strings.HasPrefix(v.Note, "Stopped: sector 3 is marked to be avoided. 0 of 2 rounds") || v.NoteKind != assist.NoteFailed {
		t.Fatalf("note %q (%s)", v.Note, v.NoteKind)
	}
	if p, _ := sectionOfID(v, assist.SectionPairs); !strings.HasSuffix(p.Items[0].Detail, "· avoided") {
		t.Fatalf("pair %+v", p.Items[0])
	}
	for _, l := range section(t, v, assist.SectionHere) {
		if strings.HasPrefix(l, "Pair trade") || strings.HasPrefix(l, "Again") {
			t.Fatalf("still offered here: %q", l)
		}
	}
	c.g.forget()
	if v := c.runID(t, "pair:3:2", "2"); v.Note != "Not going to 3: it is marked to be avoided." {
		t.Fatalf("note %q", v.Note)
	}
	if v := c.run(t, "G", "3"); v.Note != "Not going to 3: it is marked to be avoided." {
		t.Fatalf("note %q", v.Note)
	}
	c.run(t, "X", "5")
	if got := c.g.commands(); slices.Contains(got, `move {"sector":3}`) {
		t.Fatalf("moved to 3: %q", got)
	}
}

// The game's shortest course to 4 crosses 2, where mines hurt the ship
// (the game's avoid list doesn't have it): go to takes the long way
// round, a warp at a time; with no way round, it refuses.
func TestGoToDetoursHazards(t *testing.T) {
	ring := func(g *fakeGame) {
		g.warps = map[int][]int{1: {2, 5}, 2: {1, 4}, 4: {2, 6}, 5: {1, 6}, 6: {4, 5}}
		g.arrive = map[int][]map[string]any{2: {{"type": events.TypeNotice, "kind": "mine_hit", "count": 6, "sector": 2}}}
	}
	c := play(t, &memStore{}, ring)
	c.g.reveal(4, 5, 6)
	c.run(t, "G", "2")
	c.run(t, "G", "1")
	c.g.forget()
	if v := c.run(t, "G", "4"); v.Note != "Arrived at 4." {
		t.Fatalf("note %q", v.Note)
	}
	wantCommands(t, c.g, `move {"sector":5}`, `move {"sector":6}`, `move {"sector":4}`)

	c = play(t, &memStore{}, ring, func(g *fakeGame) { g.warps[6] = []int{5} })
	c.run(t, "G", "2")
	c.run(t, "G", "1")
	c.g.forget()
	if v := c.run(t, "G", "4"); v.Note != "No route to 4 that avoids your hazards." || v.NoteKind != assist.NoteFailed {
		t.Fatalf("note %q", v.Note)
	}
	wantCommands(t, c.g, `plot {"to":4}`)
}
