package assist_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/mrdon/twvault/twmp/internal/assist"
)

// kelvin16Sectors is kelvin16's map, shown.
var kelvin16Sectors = []int{673, 452, 16, 847, 207, 379, 121, 391, 200, 739}

// lastStealSrc steals at the port here, then says where the helper has
// the last steal.
const lastStealSrc = `meta = {"name": "Where"}

def main(a):
    r = steal("equipment", 5)
    l = last_steal()
    return "%s %s %s %s %s" % (r.reason, l.sector, l.guarded, l.remembered, sector(16).port.last_steal)
`

// whereSrc says where the helper has the last steal, stealing nothing.
const whereSrc = `meta = {"name": "Where"}

def main(a):
    l = last_steal()
    return "%s %s %s" % (l.sector, l.guarded, sector(16).port.last_steal)
`

// The player's last steal is remembered, and kept past the call: with
// no backport it guards nothing.
func TestLastStealRemembered(t *testing.T) {
	store := &memStore{}
	var steals []int
	c := playStore(t, store, assist.Options{Scripts: scripts(lastStealSrc)}, kelvin16(nil, nil, &steals))
	c.g.reveal(kelvin16Sectors...)
	c.quiet()
	if v := c.runID(t, "script:1", "0"); v.Note != " 16 False False True" {
		t.Fatalf("note %q", v.Note)
	}
	c.hangUp(t)
	next := playStore(t, store, assist.Options{Scripts: scripts(whereSrc)}, kelvin16(nil, nil, &steals))
	next.g.reveal(kelvin16Sectors...)
	next.quiet()
	if v := next.runID(t, "script:1", "0"); v.Note != "16 False True" {
		t.Fatalf("next call: %q", v.Note)
	}
}

// SSM doesn't start where the player last stole: a game with the
// last-steal backport would bust it. One round at 16 ends there (the
// last haul sold); the next run starts at 379, this call or the next.
func TestSSMStartsAwayFromLastSteal(t *testing.T) {
	store := &memStore{}
	var steals []int
	c := play(t, store, kelvin16(nil, nil, &steals))
	c.g.reveal(kelvin16Sectors...)
	c.quiet()
	c.runID(t, "ssm", "1", "20", "0")
	if c.g.here != 16 || !slices.Equal(steals, []int{16}) {
		t.Fatalf("at %d, steals %v", c.g.here, steals)
	}
	if it, ok := item(c.ready(t), assist.SectionHere, "ssm"); !ok || !strings.HasPrefix(it.Detail, "379 ⇄ 16 ") {
		t.Fatalf("item %+v", it)
	}
	c.runID(t, "ssm", "2", "20", "0")
	if !slices.Equal(steals, []int{16, 379, 16}) {
		t.Fatalf("steals %v", steals)
	}
	c.hangUp(t)

	steals = nil
	next := play(t, store, kelvin16(nil, nil, &steals))
	next.g.reveal(kelvin16Sectors...)
	next.quiet()
	next.runID(t, "ssm", "1", "20", "0")
	if !slices.Equal(steals, []int{379}) {
		t.Fatalf("next call: steals %v", steals)
	}
}

// With the backport, a script's second steal in a row at one port is
// refused unsent, and coming back to it warns; a new call forgets, as
// the game does.
func TestLastStealBackport(t *testing.T) {
	src := `meta = {"name": "Twice"}

def main(a):
    first = steal("equipment", 5)
    again = steal("equipment", 5)
    robbed = rob(1000)
    return "%s | %s %s %s | %s %s" % (first.reason, again.ok, again.reason, again.error, robbed.reason, last_steal().guarded)
`
	store := &memStore{}
	var steals []int
	opts := assist.Options{Scripts: scripts(src), LastSteal: true}
	c := playStore(t, store, opts, kelvin16(nil, nil, &steals))
	c.g.reveal(kelvin16Sectors...)
	c.quiet()
	want := " | False busted Stole at 16 last: a sure bust. | busted True"
	if v := c.runID(t, "script:1", "0"); v.Note != want {
		t.Fatalf("note %q\nwant %q", v.Note, want)
	}
	if !slices.Equal(steals, []int{16}) {
		t.Fatalf("steals %v", steals)
	}
	if v := c.run(t, "G", "847"); strings.Contains(v.Note, "sure bust") {
		t.Fatalf("away from 16: %q", v.Note)
	}
	if v := c.run(t, "G", "16"); !strings.Contains(v.Note, "Sector 16: stole here last, a steal or rob is a sure bust") {
		t.Fatalf("back at 16: %q", v.Note)
	}
	c.hangUp(t)

	next := playStore(t, store, opts, kelvin16(nil, nil, &steals))
	next.g.reveal(kelvin16Sectors...)
	next.quiet()
	if v := next.runID(t, "script:1", "0"); !strings.HasPrefix(v.Note, " | False busted Stole at 16 last") {
		t.Fatalf("next call: %q", v.Note)
	}
	if !slices.Equal(steals, []int{16, 16}) {
		t.Fatalf("next call's first steal not sent: %v", steals)
	}
}

// Sell-steal works one port round after round, never moving.
func TestSellStealStays(t *testing.T) {
	var steals []int
	c := kelvin16Play(t, kelvin16(nil, nil, &steals))
	it, ok := item(c.ready(t), assist.SectionHere, "sellsteal")
	if !ok || it.Detail != "16 · 118 holds a steal" || len(it.Asks) != 3 || it.Key != "" {
		t.Fatalf("item %+v", it)
	}
	v := c.runID(t, "sellsteal", "3", "20", "0")
	if v.Note != "Stole 354 holds in 3 rounds." || !slices.Equal(steals, []int{16, 16, 16}) || len(moves(c)) != 0 {
		t.Fatalf("note %q, steals %v\n%s", v.Note, steals, strings.Join(c.g.commands(), "\n"))
	}
	if c.g.cargo["equipment"] != 0 {
		t.Fatalf("the last haul wasn't sold: %v", c.g.cargo)
	}
}

// Away from a port that buys equipment, Sell-steal goes to the nearest
// first: from 121, 379.
func TestSellStealGoesToThePort(t *testing.T) {
	var steals []int
	c := kelvin16Play(t, kelvin16(nil, nil, &steals), func(g *fakeGame) { g.here = 121 })
	c.g.reveal(121)
	if it, ok := item(c.ready(t), assist.SectionHere, "sellsteal"); !ok || it.Detail != "→ 379 · 118 holds a steal" {
		t.Fatalf("item %+v", it)
	}
	if v := c.runID(t, "sellsteal", "2", "20", "0"); v.Note != "Stole 236 holds in 2 rounds." || !slices.Equal(steals, []int{379, 379}) {
		t.Fatalf("note %q, steals %v", v.Note, steals)
	}
}

// A port that won't be stolen from is left for the next nearest.
func TestSellStealMovesOn(t *testing.T) {
	var steals []int
	c := kelvin16Play(t, kelvin16(nil, map[int]bool{16: true}, &steals))
	v := c.runID(t, "sellsteal", "2", "20", "0")
	if v.Note != "Stole 236 holds in 2 rounds." || !slices.Equal(steals, []int{379, 379}) || c.g.here != 379 {
		t.Fatalf("note %q, steals %v, at %d\n%s", v.Note, steals, c.g.here, strings.Join(c.g.commands(), "\n"))
	}
}

// A game that remembers the last steal busts Sell-steal's second
// round: it isn't offered there; SSM is.
func TestSellStealHiddenWithBackport(t *testing.T) {
	c := playWith(t, assist.Options{LastSteal: true}, kelvin16(nil, nil, new([]int)))
	c.g.reveal(kelvin16Sectors...)
	c.quiet()
	v := c.ready(t)
	if _, ok := item(v, assist.SectionHere, "sellsteal"); ok {
		t.Fatal("offered with the backport")
	}
	if _, ok := item(v, assist.SectionHere, "ssm"); !ok {
		t.Fatal("no SSM")
	}
}
