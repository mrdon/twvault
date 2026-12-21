package assist_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/assist"
)

// ugSrc buys the Underground's password unless the helper knows it,
// then places a contract on Bob, and says what it saw.
const ugSrc = `meta = {"name": "Go evil"}

def main(a):
    known = underground_known()
    if not known:
        p = underground_password()
    r = underground_bounty("Bob", 25000)
    return "%s %s %s %s %s" % (known, r.ok, r.reason, r.alignment, alignment())
`

// grimy answers the StarDock's errands as 1.03d's actions do: the
// password with its notice, a contract with the alignment it cost, a
// wrong password turned away.
func grimy(g *fakeGame) {
	g.status = map[string]any{"alignment": 50}
	g.ext = func(g *fakeGame, action string, args, done map[string]any) []map[string]any {
		switch action {
		case "underground_password":
			done["password"] = "JAWS"
			return []map[string]any{{"type": events.TypeNotice, "kind": "underground_password", "password": "JAWS"}}
		case "underground_bounty":
			if args["password"] != "JAWS" {
				done["ok"], done["reason"] = false, events.ReasonRefused
				return []map[string]any{{"type": events.TypeNotice, "kind": "underground_turned_away"}}
			}
			done["alignment"] = -100
			return []map[string]any{{"type": events.TypeNotice, "kind": "alignment_changed", "count": -100},
				{"type": events.TypeNotice, "kind": "contract_posted", "who": "BOB", "count": 25000}}
		}
		done["ok"], done["reason"] = false, events.ReasonRefused
		return nil
	}
}

// The password is bought once and kept in the game's notebook, past
// the call; a contract moves the alignment the helper knows; a password
// the door turns away is forgotten.
func TestUndergroundPasswordRemembered(t *testing.T) {
	store := &memStore{}
	c := playStore(t, store, assist.Options{Scripts: scripts(ugSrc)}, grimy)
	c.quiet()
	if v := c.runID(t, "script:1", "0"); v.Note != "False True  -100 -50" {
		t.Fatalf("note %q", v.Note)
	}
	if got := c.g.commands(); !slices.Contains(got, `underground_bounty {"credits":25000,"password":"JAWS","who":"Bob"}`) {
		t.Fatalf("sent %q", got)
	}
	c.hangUp(t)

	next := playStore(t, store, assist.Options{Scripts: scripts(ugSrc)}, grimy)
	next.quiet()
	if v := next.runID(t, "script:1", "0"); v.Note != "True True  -100 -50" {
		t.Fatalf("next call: %q", v.Note)
	}
	if got := next.g.commands(); slices.Contains(got, `underground_password {}`) {
		t.Fatalf("bought it again: %q", got)
	}
	next.hangUp(t)

	// The password changed in the game: the door turns it away, and
	// the helper forgets it.
	changed := func(g *fakeGame) {
		grimy(g)
		inner := g.ext
		g.ext = func(g *fakeGame, action string, args, done map[string]any) []map[string]any {
			if action == "underground_bounty" {
				args["password"] = "OLD"
			}
			return inner(g, action, args, done)
		}
	}
	last := playStore(t, store, assist.Options{Scripts: scripts(ugSrc)}, changed)
	last.quiet()
	if v := last.runID(t, "script:1", "0"); v.Note != "True False refused None 50" {
		t.Fatalf("turned away: %q", v.Note)
	}
	last.hangUp(t)
	again := playStore(t, store, assist.Options{Scripts: scripts(`meta = {"name": "Known"}

def main(a):
    return str(underground_known())
`)}, grimy)
	again.quiet()
	if v := again.runID(t, "script:1", "0"); v.Note != "False" {
		t.Fatalf("still known: %q", v.Note)
	}
}

// With no password known, underground_bounty is an error naming the
// way to get one, and sends nothing.
func TestUndergroundBountyNeedsPassword(t *testing.T) {
	c := playStore(t, &memStore{}, assist.Options{Scripts: scripts(`meta = {"name": "Evil"}

def main(a):
    underground_bounty("Bob", 1000)
`)}, grimy)
	c.quiet()
	v := c.runID(t, "script:1", "0")
	if !strings.Contains(v.Note, "call underground_password() at the StarDock first") {
		t.Fatalf("note %q", v.Note)
	}
	if got := c.g.commands(); slices.ContainsFunc(got, func(s string) bool { return strings.HasPrefix(s, "underground_bounty") }) {
		t.Fatalf("sent %q", got)
	}
}
