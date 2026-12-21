package assist_test

import (
	"strings"
	"testing"

	"github.com/mrdon/twvault/twmp/internal/assist"
)

// A script's move goes round a sector a density scan doubts (likely
// someone's ship) by a known route, rather than refusing the trip.
func TestScriptMoveGoesRoundSuspect(t *testing.T) {
	src := `meta = {"name": "Round"}

def main(a):
    scan("density")
    for i in range(10):
        if here() == 14:
            return "in 14"
        r = move(14)
        if not r.ok:
            return r.error
        scan("density")
    return "lost"
`
	c := playWith(t, assist.Options{Scripts: scripts(src)}, withScanner("density"), func(g *fakeGame) {
		g.here = 11
		g.warps = map[int][]int{11: {12}, 12: {11, 13, 15}, 13: {12, 14}, 15: {12, 14}, 14: {13, 15}}
		g.mass = map[int]int{13: 5}
	})
	c.g.reveal(11, 12, 13, 14, 15)
	v := c.runID(t, "script:1", "0")
	cmds := strings.Join(c.g.commands(), "\n")
	if v.Note != "in 14" || strings.Contains(cmds, `move {"sector":13}`) {
		t.Fatalf("note %q\n%s", v.Note, cmds)
	}
}

// dead_ends() lists the dead ends and bubbles a script may go to,
// nearest first, never one whose sector a density scan doubts.
func TestDeadEndsSkipSuspects(t *testing.T) {
	src := `meta = {"name": "Ends"}

def main(a):
    scan("density")
    return " ".join(["%s:%d" % (p.kind, p.sector) for p in dead_ends()])
`
	c := playWith(t, assist.Options{Scripts: scripts(src)}, withScanner("density"), func(g *fakeGame) {
		g.here = 12
		g.warps = map[int][]int{11: {12}, 12: {11, 13, 15}, 13: {12}, 15: {12, 16}, 16: {15}}
		g.mass = map[int]int{13: 5}
	})
	c.g.reveal(11, 12, 13, 15, 16)
	if v := c.runID(t, "script:1", "0"); v.Note != "dead_end:11 bubble:16 dead_end:16" {
		t.Fatalf("note %q", v.Note)
	}
}

// A sector with a known one-way warp in is no dead end, a sector with
// an unexplored neighbour is in no bubble, and bubbles() lists the
// bubbles only.
func TestPocketsNeedKnownWarps(t *testing.T) {
	src := `meta = {"name": "Ends"}

def main(a):
    d = " ".join(["%s:%d" % (p.kind, p.sector) for p in dead_ends()])
    b = " ".join(["%d" % p.sector for p in bubbles()])
    return d + " | " + b
`
	c := playWith(t, assist.Options{Scripts: scripts(src)}, func(g *fakeGame) {
		g.here = 12
		g.warps = map[int][]int{11: {12}, 12: {11, 13, 15, 17}, 13: {12}, 14: {11, 18}, 15: {12, 16}, 16: {15}, 17: {12, 19}, 19: {17, 20}}
	})
	c.g.reveal(11, 12, 13, 14, 15, 16, 17, 19)
	if v := c.runID(t, "script:1", "0"); v.Note != "dead_end:13 bubble:16 dead_end:16 | 16" {
		t.Fatalf("note %q", v.Note)
	}
}
