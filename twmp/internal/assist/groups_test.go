package assist_test

import (
	"slices"
	"testing"

	"github.com/mrdon/twvault/twmp/internal/assist"
	"github.com/mrdon/twvault/twmp/internal/assist/textui"
)

// likely is the IDs of the View's Likely items, each once, and its
// open kinds.
func likely(v assist.View) (ids, kinds []string) {
	for _, s := range v.Sections {
		for _, it := range s.Items {
			if it.Likely && !slices.Contains(ids, it.ID) {
				ids = append(ids, it.ID)
			}
		}
	}
	for _, g := range v.Groups {
		if g.Likely {
			kinds = append(kinds, g.ID)
		}
	}
	return ids, kinds
}

func kindsOf(v assist.View) []string {
	var out []string
	for _, g := range v.Groups {
		out = append(out, g.ID)
	}
	return out
}

// A busy spot: Home's sector with a port in a pair, a citadel with
// goods, and Bob's ship. Every action has its kind; with a ship to
// fight, Fight is what's open and the rest fold.
func TestGroupsBusySpot(t *testing.T) {
	c := play(t, &memStore{}, func(g *fakeGame) {
		g.trade[4] = "SBS"
		g.citadel, g.stored = 1, map[string]int{"fuel_ore": 30}
		g.status = map[string]any{"alignment": -500, "experience": 1000, "holds": 20}
		g.shown = map[int]map[string]any{4: {"traders": []map[string]any{{"name": "Bob", "ship_type": "Merchant Cruiser", "fighters": 40}}}}
	})
	c.g.reveal(2, 3)
	atHome(t, c)
	v := c.ready(t)
	if got, want := kindsOf(v), []string{assist.GroupFight, assist.GroupTrade, assist.GroupMove, assist.GroupPlanet}; !slices.Equal(got, want) {
		t.Fatalf("kinds %q, want %q", got, want)
	}
	ids, kinds := likely(v)
	if !slices.Equal(ids, []string{"attack"}) || !slices.Equal(kinds, []string{assist.GroupFight}) {
		t.Fatalf("likely %q in %q:\n%s", ids, kinds, textui.Groups(v))
	}
	for id, want := range map[string]string{"trade": assist.GroupTrade, "tradeto:3": assist.GroupTrade, "ssm": assist.GroupTrade,
		"deposit:4:1:Home": assist.GroupPlanet, "haul:4:1:Home": assist.GroupPlanet} {
		if it, ok := item(v, assist.SectionHere, id); !ok || it.Group != want {
			t.Errorf("%s: group %q (offered %v), want %q", id, it.Group, ok, want)
		}
	}
	// Reports and settings aren't actions: no kind.
	for _, sec := range []string{assist.SectionReports, assist.SectionSettings} {
		s, _ := textui.Section(v, sec)
		for _, it := range s.Items {
			if it.Group != "" || it.Likely {
				t.Errorf("%s %s: group %q likely %v", sec, it.ID, it.Group, it.Likely)
			}
		}
	}
	// Folded kinds keep their keys: Haul is still picked by 7.
	if it, ok := textui.Pick(v, "7"); !ok || it.ID != "haul:4:1:Home" {
		t.Fatalf("7 picks %+v", it)
	}
	want := "-- Fight\n  5  Attack\n+ Trade (5)\n+ Move (3)\n+ Planets (3)\n"
	if got := textui.Groups(v); got != want {
		t.Fatalf("groups:\n%s\nwant:\n%s", got, want)
	}
}

// At a port, trading is what's open; with your planet there and no
// ship to fight, the port still comes first; Explore from here folds
// under Move.
func TestGroupsAtAPort(t *testing.T) {
	c := play(t, &memStore{})
	v := at(t, c, 2)
	ids, kinds := likely(v)
	if !slices.Contains(ids, "trade") || !slices.Equal(kinds, []string{assist.GroupTrade}) {
		t.Fatalf("likely %q in %q:\n%s", ids, kinds, textui.Groups(v))
	}
	if it, ok := item(v, assist.SectionHere, "explore"); ok && it.Likely {
		t.Fatalf("explore likely at a port: %+v", it)
	}
}

// With only somewhere new to go, Move is open; after a run, Again is
// likely too, under the kind of what it repeats (Smart move: Go to's
// Again is never offered where it would arrive).
func TestGroupsMoveAndAgain(t *testing.T) {
	c := play(t, &memStore{}, func(g *fakeGame) { g.scanner = "density" })
	v := c.ready(t)
	if ids, kinds := likely(v); !slices.Equal(ids, []string{"explore"}) || !slices.Equal(kinds, []string{assist.GroupMove}) {
		t.Fatalf("at the start: likely %q in %q:\n%s", ids, kinds, textui.Groups(v))
	}
	c.g.reveal(2, 3)
	v = c.run(t, "M", "2")
	it, ok := item(v, assist.SectionHere, "again")
	if !ok || !it.Likely || it.Group != assist.GroupMove {
		t.Fatalf("again %+v (offered %v):\n%s", it, ok, textui.Menu(v))
	}
	// At port 2: Trade open for the port, Move for Again.
	if _, kinds := likely(v); !slices.Equal(kinds, []string{assist.GroupTrade, assist.GroupMove}) {
		t.Fatalf("kinds open %q:\n%s", kinds, textui.Groups(v))
	}
}
