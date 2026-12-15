package assist_test

import (
	"testing"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/assist"
)

// ring is 1 - 2 - 4 the short way, 1 - 5 - 6 - 4 the long way.
func ring(g *fakeGame) {
	g.warps = map[int][]int{1: {2, 5}, 2: {1, 4}, 4: {2, 6}, 5: {1, 6}, 6: {4, 5}}
}

// minedTwo puts mines in 2 that hurt the ship on arrival, and that its
// display shows, as 1.03d's does.
func minedTwo(g *fakeGame) {
	g.arrive = map[int][]map[string]any{2: {{"type": events.TypeNotice, "kind": "mine_hit", "count": 6, "sector": 2}}}
	g.shown = map[int]map[string]any{2: {"mines": map[string]any{"count": 94, "owner": "Bob"}}}
}

// Go to flies the game's course, the shortest there is, even when the
// helper's own map knows only a longer way.
func TestGoToTakesTheGamesCourse(t *testing.T) {
	c := play(t, &memStore{}, ring)
	c.g.reveal(5, 6)
	c.g.forget()
	if v := c.run(t, "G", "4"); v.Note != "Arrived at 4." {
		t.Fatalf("note %q", v.Note)
	}
	wantCommands(t, c.g, `plot {"to":4}`, `move {"sector":2}`, `move {"sector":4}`)
}

// A course through a sector the ship was hurt in is refused, naming
// it; once the game avoids it, its course goes round and Go to takes it.
func TestGoToRefusesHazardOnCourse(t *testing.T) {
	c := play(t, &memStore{}, ring, minedTwo)
	c.run(t, "G", "2")
	c.run(t, "G", "1")
	c.g.forget()
	v := c.run(t, "G", "4")
	if v.Note != "Not going to 4: the game's course runs through 2 (hit by mines there)." || v.NoteKind != assist.NoteFailed {
		t.Fatalf("note %q (%s)", v.Note, v.NoteKind)
	}
	wantCommands(t, c.g, `plot {"to":4}`)

	c.g.mu.Lock()
	c.g.avoid = map[int]bool{2: true}
	c.g.mu.Unlock()
	c.g.forget()
	if v := c.run(t, "G", "4"); v.Note != "Arrived at 4." {
		t.Fatalf("note %q", v.Note)
	}
	wantCommands(t, c.g, `plot {"to":4}`, `move {"sector":5}`, `move {"sector":6}`, `move {"sector":4}`)
}

// No course at all: the note says the game's computer found none.
func TestGoToNoCourse(t *testing.T) {
	c := play(t, &memStore{})
	v := c.run(t, "G", "9")
	if v.Note != "No course to 9: the game's computer finds no course around the sectors it avoids." || v.NoteKind != assist.NoteFailed {
		t.Fatalf("note %q (%s)", v.Note, v.NoteKind)
	}
	wantCommands(t, c.g, `plot {"to":9}`)
}

// Smart move asks the game for its course, and refuses one through a
// hazard, naming it, before a warp.
func TestSmartMoveRefusesHazardOnCourse(t *testing.T) {
	c := play(t, &memStore{}, withScanner("density"), ring, minedTwo)
	c.run(t, "G", "2")
	c.run(t, "G", "1")
	c.g.forget()
	v := c.run(t, "M", "4")
	if v.Note != "Not going to 4: the game's course runs through 2 (hit by mines there)." || v.NoteKind != assist.NoteFailed {
		t.Fatalf("note %q (%s)", v.Note, v.NoteKind)
	}
	wantCommands(t, c.g, `plot {"to":4}`)
}

func TestSmartMoveNoCourse(t *testing.T) {
	c := play(t, &memStore{}, withScanner("density"), outside)
	v := c.run(t, "M", "19")
	if v.Note != "No course to 19: the game's computer finds no course around the sectors it avoids." || v.NoteKind != assist.NoteFailed {
		t.Fatalf("note %q (%s)", v.Note, v.NoteKind)
	}
}

// A warp the game stops says why in the helper's words.
func TestSmartMoveBlocked(t *testing.T) {
	c := play(t, &memStore{}, withScanner("density"), outside, func(g *fakeGame) { g.blockAt = 13 })
	v := c.run(t, "M", "14")
	if v.Note != "Stopped in 13: blocked in 13." || v.NoteKind != assist.NoteFailed {
		t.Fatalf("note %q (%s)", v.Note, v.NoteKind)
	}
}

// Ferrengal is a sector like any other to a player's helper: rivals
// keep out of it for good, but a player may fight in and take it, so
// only what is seen there keeps the helper out.
func TestFerrengalPlainForPlayer(t *testing.T) {
	c := play(t, &memStore{}, outside, func(g *fakeGame) {
		g.shown = map[int]map[string]any{12: {"planets": []map[string]any{{"name": "Ferrengal", "class": "M"}}}}
	})
	c.g.reveal(12, 13)
	c.quiet()
	c.g.forget()
	if v := c.run(t, "G", "13"); v.Note != "Arrived at 13." {
		t.Fatalf("note %q", v.Note)
	}
}
