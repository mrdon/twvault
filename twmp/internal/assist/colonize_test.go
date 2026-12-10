package assist_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/assist"
	"github.com/mrdon/twvault/twmp/internal/assist/textui"
)

const homeID = "colonize:4:1:Home"

// atHome flies to 4, where Home's display (and another trader's
// planet's, in 3) teaches the helper the planets.
func atHome(t *testing.T, c *call) {
	t.Helper()
	c.run(t, "G", "4")
	theirs := map[string]any{"type": events.TypePlanet, "number": 2, "sector": 3, "name": "Theirs",
		"owner": "Bob", "products": []any{}}
	c.g.mu.Lock()
	home := c.g.home()
	c.g.mu.Unlock()
	c.g.wait([]map[string]any{home, theirs}, nil)
	c.v.until(t, "Home known", func(v assist.View) bool { return len(section(t, v, assist.SectionPlanets)) == 1 })
	c.g.forget()
}

// F10: one trip ferries colonists from Terra to the player's planet.
func TestColonize(t *testing.T) {
	store := &memStore{}
	c := play(t, store)
	atHome(t, c)
	v := c.ready(t)
	if p := section(t, v, assist.SectionPlanets); !slices.Equal(p, []string{"Colonize Home (4)"}) {
		t.Fatalf("planets %q", p) // another trader's planet is never listed
	}
	if h := section(t, v, assist.SectionHere); !slices.Contains(h, "Colonize Home") {
		t.Fatalf("not offered at its sector: %q", h)
	}
	if v := c.runID(t, homeID, "1", "Organics"); v.Note != "Done. 1 trip, 20 colonists to Home." {
		t.Fatalf("note %q", v.Note)
	}
	// A warp at a time, along the game's course.
	wantCommands(t, c.g, `plot {"to":1}`, `move {"sector":3}`, `move {"sector":2}`, `move {"sector":1}`, `land {}`,
		`planet {"take":{"colonists":"max"}}`, `plot {"to":4}`, `move {"sector":2}`, `move {"sector":3}`, `move {"sector":4}`, `land {"planet":1}`, `planet {"leave":{"colonists":{"organics":"all"}}}`, `liftoff {}`)

	// The answers are the next defaults, on the next call too.
	c.hangUp(t)
	next := play(t, store)
	s, _ := textui.Section(next.ready(t), assist.SectionPlanets)
	if a := s.Items[0].Asks; a[0].Default != "1" || a[1].Default != "Organics" ||
		!slices.Equal(a[1].Choices, []string{"Fuel Ore", "Organics", "Equipment"}) {
		t.Fatalf("asks %+v", a)
	}
}

// F10: stop is taken where the ship is at the command prompt.
func TestColonizeStop(t *testing.T) {
	gate := make(chan struct{})
	c := play(t, &memStore{})
	atHome(t, c)
	c.g.mu.Lock()
	c.g.gate = gate
	c.g.mu.Unlock()
	c.in <- assist.Input{Run: homeID, Answers: []string{"2"}}
	sentN := func(n int) {
		for len(c.g.commands()) < n {
			c.quiet()
		}
	}
	sentN(1)
	gate <- struct{}{} // move 1
	sentN(2)
	gate <- struct{}{} // land on Terra
	sentN(3)
	c.in <- assist.Input{Stop: true}
	c.v.until(t, "stopping", func(v assist.View) bool { return v.Running != nil && v.Running.Stopping })
	gate <- struct{}{} // take colonists: Terra lifts off
	v := c.v.until(t, "stopped", func(v assist.View) bool { return v.Ready && v.Note != "" })
	if v.Note != "Stopped. 0 trips, 0 colonists to Home." {
		t.Fatalf("note %q", v.Note)
	}
	if n := len(c.g.commands()); n != 3 {
		t.Fatalf("sent %q", c.g.commands())
	}
}

// F10: a planet that is no longer the player's ends it, off the planet.
func TestColonizeLost(t *testing.T) {
	c := play(t, &memStore{})
	atHome(t, c)
	c.g.mu.Lock()
	c.g.owner = "Bob"
	c.g.mu.Unlock()
	v := c.runID(t, homeID, "1")
	if !strings.HasPrefix(v.Note, "Home is no longer yours.") {
		t.Fatalf("note %q", v.Note)
	}
	if got := c.g.commands(); got[len(got)-1] != "liftoff {}" {
		t.Fatalf("left on the planet: %q", got)
	}
	if len(section(t, v, assist.SectionPlanets)) != 0 {
		t.Fatal("a lost planet still listed")
	}
}

// F10: it never makes room by dumping cargo.
func TestColonizeFullHolds(t *testing.T) {
	c := play(t, &memStore{})
	atHome(t, c)
	c.g.mu.Lock()
	c.g.cargo["fuel_ore"] = holds
	c.g.mu.Unlock()
	c.g.wait(nil, nil)
	c.v.until(t, "full", func(v assist.View) bool { return v.Ship != nil && v.Ship.Cargo != nil && v.Ship.Cargo.FuelOre == holds })
	if v := c.runID(t, homeID, "1"); v.Note != "Stopped: no empty holds for colonists. 0 trips, 0 colonists to Home." {
		t.Fatalf("note %q", v.Note)
	}
	wantCommands(t, c.g)
}

// Colonists already aboard go to the planet first, not to Terra (with
// full holds the run would end before it began); the trips asked for
// follow.
func TestColonizeAboardFirst(t *testing.T) {
	c := play(t, &memStore{})
	atHome(t, c)
	c.g.mu.Lock()
	c.g.aboard = holds
	c.g.mu.Unlock()
	c.g.wait(nil, nil)
	c.v.until(t, "aboard", func(v assist.View) bool {
		return v.Ship != nil && v.Ship.Colonists != nil && *v.Ship.Colonists == holds
	})
	if v := c.runID(t, homeID, "1", "Organics"); v.Note != "Done. 1 trip, 40 colonists to Home." {
		t.Fatalf("note %q", v.Note)
	}
	wantCommands(t, c.g, `land {"planet":1}`, `planet {"leave":{"colonists":{"organics":"all"}}}`, `liftoff {}`,
		`plot {"to":1}`, `move {"sector":3}`, `move {"sector":2}`, `move {"sector":1}`, `land {}`,
		`planet {"take":{"colonists":"max"}}`, `plot {"to":4}`, `move {"sector":2}`, `move {"sector":3}`, `move {"sector":4}`,
		`land {"planet":1}`, `planet {"leave":{"colonists":{"organics":"all"}}}`, `liftoff {}`)
}

// A take Terra refuses ends the run with the game's reason, off Terra.
func TestColonizeTerraRefuses(t *testing.T) {
	c := play(t, &memStore{})
	atHome(t, c)
	c.g.mu.Lock()
	c.g.terraNo = "There aren't that many people here."
	c.g.mu.Unlock()
	v := c.runID(t, homeID, "1", "Organics")
	if v.Note != "Stopped: Terra gave no colonists: There aren't that many people here. 0 trips, 0 colonists to Home." {
		t.Fatalf("note %q", v.Note)
	}
	if got := c.g.commands(); got[len(got)-1] != "liftoff {}" {
		t.Fatalf("left on Terra: %q", got)
	}
}
