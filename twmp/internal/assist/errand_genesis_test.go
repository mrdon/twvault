package assist_test

import (
	"strings"
	"testing"

	"github.com/mrdon/twvault/twmp/internal/assist"
)

// Make a planet launches a Genesis torpedo here and names the planet;
// a name taken here gets a number. Without a torpedo it isn't offered.
func TestMakePlanetItem(t *testing.T) {
	c := play(t, &memStore{}, func(g *fakeGame) { g.here, g.gear, g.torps = 3, true, 2 })
	c.g.reveal(3)
	v := c.ready(t)
	it, ok := item(v, assist.SectionCommands, "genesis")
	if !ok || it.Asks[0].Default != "Kelvin" || !strings.Contains(it.Detail, "2 Genesis torpedoes") {
		t.Fatalf("item %+v", it)
	}
	if v := c.runID(t, "genesis", "", "0"); v.Note != "Made planet Kelvin in sector 3." {
		t.Fatalf("note %q\n%s", v.Note, strings.Join(c.g.commands(), "\n"))
	}
	if !strings.Contains(strings.Join(c.g.commands(), "\n"), `genesis {"name":"Kelvin"}`) {
		t.Fatalf("commands %q", c.g.commands())
	}
	c = play(t, &memStore{}, func(g *fakeGame) { g.here, g.gear, g.torps = 3, true, 0 })
	c.g.reveal(3)
	if _, ok := item(c.ready(t), assist.SectionCommands, "genesis"); ok {
		t.Fatal("offered with no torpedo aboard")
	}
}
