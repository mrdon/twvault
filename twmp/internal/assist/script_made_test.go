package assist_test

import (
	"strings"
	"testing"

	"github.com/mrdon/twvault/twmp/internal/assist"
)

// A planet the run made is in its ending note however the run ends:
// a move that fails afterwards doesn't hide it (Bridge, 2026-12-21).
func TestRunNoteSaysPlanetMade(t *testing.T) {
	src := `meta = {"name": "Planet then go"}

def main(a):
    if not genesis("Bubble").ok:
        stop("no planet", kind = "failed")
    r = move(99)
    if not r.ok:
        stop("Move failed: " + (r.error or r.reason), kind = "failed")
    return "went"
`
	c := playWith(t, assist.Options{Scripts: scripts(src)}, func(g *fakeGame) { g.gear, g.torps = true, 1 })
	v := c.runID(t, "script:1", "0")
	if !strings.HasPrefix(v.Note, "Move failed") || !strings.Contains(v.Note, "Made planet Bubble in sector 1.") {
		t.Fatalf("note %q", v.Note)
	}
}
