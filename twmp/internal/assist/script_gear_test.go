package assist_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/mrdon/twvault/twmp/internal/assist"
)

// Planet busting by script: genesis, land on it by name, destroy it,
// while gear() (looked at again after each) says there are torpedoes
// and detonators; then restock with buy.
func TestScriptBustsPlanets(t *testing.T) {
	src := `meta = {"name": "Bust"}

def main(a):
    n = 0
    for i in range(10):
        g = gear()
        if g.genesis_torpedoes == 0 or g.atomic_detonators == 0:
            break
        name = "Bust %d" % n
        if not genesis(name).ok:
            stop("genesis failed", "failed")
        land(name=name)
        if not destroy_planet().ok:
            stop("detonate failed", "failed")
        n += 1
    b = buy({"genesis_torpedoes": "max", "atomic_detonators": "max"})
    return "busted %d, bought %d, now %d" % (n, len(b.bought), gear().genesis_torpedoes)
`
	c := playWith(t, assist.Options{Scripts: scripts(src)}, func(g *fakeGame) { g.gear, g.torps, g.dets = true, 2, 3 })
	v := c.runID(t, "script:1", "0")
	if v.Note != "busted 2, bought 2, now 5" {
		t.Fatalf("note %q", v.Note)
	}
	if got := strings.Count(strings.Join(c.g.commands(), "\n"), "info"); got != 5 {
		t.Fatalf("%d info looks, want one after each genesis, destroy and buy:\n%q", got, c.g.commands())
	}
}

// A script may blow up only a planet its own run made.
func TestScriptDestroysOnlyItsOwnPlanet(t *testing.T) {
	src := `meta = {"name": "Boom"}

def main(a):
    land()
    destroy_planet()
`
	c := playWith(t, assist.Options{Scripts: scripts(src)}, func(g *fakeGame) { g.here, g.dets = 4, 3 })
	n := c.quiet()
	c.in <- assist.Input{Run: "script:1", Answers: []string{"0"}}
	// It ends landed: no settled view at the command prompt to wait for.
	v := c.v.after(t, n, "refused", func(v assist.View) bool { return v.NoteKind == assist.NoteFailed })
	if !strings.Contains(v.Note, "only a planet this run made") || slices.Contains(c.g.commands(), "destroy_planet {}") {
		t.Fatalf("note %q, commands %q", v.Note, c.g.commands())
	}
}

// The menu's Planet bust busts until the gear runs out, then restocks
// at the StarDock and comes back, while credits last.
func TestPlanetBustItem(t *testing.T) {
	c := play(t, &memStore{}, func(g *fakeGame) { g.here, g.gear, g.torps, g.dets, g.dock = 3, true, 2, 3, 2 })
	c.g.reveal(2)
	v := c.ready(t)
	it, ok := item(v, assist.SectionCommands, "bust")
	if !ok || it.Key != "B" || it.Detail != "2 torpedoes · 3 detonators" {
		t.Fatalf("item %+v", it)
	}
	if v := c.runID(t, "bust", "0", "no", "0", "0"); v.Note != "Busted 2 planets; out of Genesis torpedoes or Atomic Detonators." {
		t.Fatalf("no restock: %q", v.Note)
	}
	// Out of torpedoes: it restocks first. 10,000 credits: two restocks
	// of 4,000 (5 of each), then too few.
	v = c.runID(t, "bust", "0", "yes", "2000", "0")
	if v.Note != "Busted 10 planets. Restock: keeping 2000 credits." || c.g.here != 3 {
		t.Fatalf("restock: %q, in %d\n%s", v.Note, c.g.here, strings.Join(c.g.commands(), "\n"))
	}
}
