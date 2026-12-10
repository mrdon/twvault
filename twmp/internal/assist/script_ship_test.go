package assist_test

import (
	"testing"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/assist"
)

// The ship's alignment, fighters and shields, and what the sector
// display showed of a sector's ships, fighters and mines, are a
// script's to read; a port that busted the player says so.
func TestScriptShipQueries(t *testing.T) {
	src := `meta = {"name": "Look"}

def main(a):
    s = sector(1)
    t = s.traders[0]
    out = "%d %d %d | %s %s %s %d | %d %s %s | %d %s" % (alignment(), fighters(), shields(),
        t.name, t.kind, t.ship_type, t.fighters, s.fighters.count, s.fighters.owner, s.fighters.mode,
        s.mines.count, s.mines.owner)
    move(2)
    return out + " | %s %s %s" % (sector(2).port.busted, sector(3).port.busted, sector(3).mines)
`
	c := playWith(t, assist.Options{Scripts: scripts(src)}, func(g *fakeGame) {
		g.fighters, g.status = 40, map[string]any{"alignment": -150, "shields": 55}
		g.shown = map[int]map[string]any{1: {
			"traders":  []map[string]any{{"name": "Bob", "kind": "ferrengi", "ship_type": "Scout Marauder", "fighters": 25}},
			"fighters": map[string]any{"count": 10, "owner": "Bob", "mode": "defensive"},
			"mines":    map[string]any{"count": 3, "owner": "yours"}}}
		g.arrive = map[int][]map[string]any{2: {{"type": events.TypeNotice, "kind": "busted"}}}
	})
	c.g.reveal(3)
	v := c.runID(t, "script:1", "0")
	want := "-150 40 55 | Bob ferrengi Scout Marauder 25 | 10 Bob defensive | 3 yours | True False None"
	if v.Note != want {
		t.Fatalf("note %q\nwant %q", v.Note, want)
	}
}

// Before the game shows them, the ship's queries are None.
func TestScriptShipQueriesUnknown(t *testing.T) {
	src := `meta = {"name": "Look"}

def main(a):
    return "%s %s %s" % (alignment(), shields(), len(sector(500).traders))
`
	c := playWith(t, assist.Options{Scripts: scripts(src)})
	if v := c.runID(t, "script:1", "0"); v.Note != "None None 0" {
		t.Fatalf("note %q", v.Note)
	}
}

// buy passes the Emporium's other items through as the event API names
// them.
func TestScriptBuysGadgets(t *testing.T) {
	src := `meta = {"name": "Shop"}

def main(a):
    buy({"holo_scanner": 1, "photon_missiles": 2, "planet_scanner": 1, "transwarp": 1})
    return "ok"
`
	c := playWith(t, assist.Options{Scripts: scripts(src)})
	c.runID(t, "script:1", "0")
	want := `buy {"items":{"holo_scanner":1,"photon_missiles":2,"planet_scanner":1,"transwarp":1}}`
	if got := c.g.commands(); len(got) == 0 || got[0] != want {
		t.Fatalf("sent %q", got)
	}
}
