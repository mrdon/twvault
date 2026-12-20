package assist_test

import (
	"strings"
	"testing"

	"github.com/mrdon/twvault/twmp/internal/assist"
)

// 1.03d's port remembers the trader it last caught: a steal or rob
// there again busts them outright (the real game, December 2026: four
// steals in a row at one port went through; once caught, the next was
// "You suddenly remember that you were caught stealing here before").
// So a script's steal at a port that busted the player is refused,
// with nothing sent, and its rob likewise.
func TestScriptStealAtBustedPort(t *testing.T) {
	src := `meta = {"name": "Twice"}

def main(a):
    first = steal("equipment", 5)
    again = steal("equipment", 5)
    robbed = rob(1000)
    return "%s | %s %s %s %d | %s" % (first.reason, again.ok, again.reason, again.error, again.stolen, robbed.reason)
`
	var steals []int
	c := playStore(t, &memStore{}, assist.Options{Scripts: scripts(src)}, kelvin16(map[int]bool{16: true}, nil, &steals))
	c.g.reveal(673, 452, 16, 847, 207, 379, 121, 391, 200, 739)
	c.quiet()
	v := c.runID(t, "script:1", "0")
	want := "busted | False busted Busted at 16 before: a sure bust. 0 | busted"
	if v.Note != want {
		t.Fatalf("note %q\nwant %q", v.Note, want)
	}
	sent := 0
	for _, cmd := range c.g.commands() {
		if strings.Contains(cmd, "steal") || strings.Contains(cmd, "rob") {
			sent++
		}
	}
	if sent != 1 {
		t.Fatalf("sent %d steals and robs:\n%s", sent, strings.Join(c.g.commands(), "\n"))
	}
}

// Back at a port that busted them, the player is warned on arrival:
// the helper can't stop a steal typed by hand.
func TestBustedPortWarnsOnArrival(t *testing.T) {
	store := &memStore{}
	c := play(t, store, kelvin16(map[int]bool{16: true}, nil, new([]int)))
	c.g.reveal(673, 452, 16, 847, 207, 379, 121, 391, 200, 739)
	c.quiet()
	c.runID(t, "ssm", "5", "20", "0")
	c.hangUp(t)
	next := play(t, store, kelvin16(nil, nil, new([]int)))
	if v := next.ready(t); !strings.Contains(v.Note, "Sector 16: busted here, a steal or rob is a sure bust") {
		t.Fatalf("note %q", v.Note)
	}
}

// Go to ending at a port that busted them warns as arriving by hand
// does: the errand's own arrival note carries it.
func TestBustedPortWarnsAfterGoTo(t *testing.T) {
	store := &memStore{}
	c := play(t, store, kelvin16(map[int]bool{16: true}, nil, new([]int)))
	c.g.reveal(673, 452, 16, 847, 207, 379, 121, 391, 200, 739)
	c.quiet()
	c.runID(t, "ssm", "5", "20", "0")
	c.hangUp(t)
	next := play(t, store, kelvin16(nil, nil, new([]int)))
	next.g.reveal(673, 452, 16, 847, 207, 379, 121, 391, 200, 739)
	next.ready(t)
	if v := next.run(t, "G", "847"); strings.Contains(v.Note, "sure bust") {
		t.Fatalf("away from 16: %q", v.Note)
	}
	if v := next.run(t, "G", "16"); !strings.Contains(v.Note, "Sector 16: busted here, a steal or rob is a sure bust") || v.NoteRoutine {
		t.Fatalf("back at 16: %q, routine %v", v.Note, v.NoteRoutine)
	}
}
