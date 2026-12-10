package assist_test

import (
	"slices"
	"testing"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/assist"
)

// At Home (sector 4) with a citadel and fuel ore on it: Deposit puts
// the credits above what is kept in its treasury, Haul sells its fuel
// ore at 3, the nearest port that buys it, a load a trip.
func TestPlanetDepositAndHaul(t *testing.T) {
	c := play(t, &memStore{}, func(g *fakeGame) {
		g.citadel, g.stored = 1, map[string]int{"fuel_ore": 30}
		g.ext = func(g *fakeGame, action string, args, done map[string]any) []map[string]any {
			if action != "treasury" || g.prompt != events.PromptPlanet {
				done["ok"], done["reason"] = false, events.ReasonRefused
			}
			return nil
		}
	})
	atHome(t, c)
	v := c.ready(t)
	dep, ok1 := item(v, assist.SectionHere, "deposit:4:1:Home")
	haul, ok2 := item(v, assist.SectionHere, "haul:4:1:Home")
	if !ok1 || !ok2 || haul.Detail != "Fuel Ore" || !slices.Equal(haul.Asks[0].Choices, []string{"Fuel Ore"}) {
		t.Fatalf("items %+v %+v", dep, haul)
	}

	if v := c.runID(t, dep.ID, "1000", "0"); v.Note != "Deposited 9000 credits in Home's treasury." {
		t.Fatalf("deposit: %q", v.Note)
	}
	wantCommands(t, c.g, `land {"planet":1}`, `treasury {"deposit":9000}`, `liftoff {}`)

	c.g.forget()
	if v := c.runID(t, haul.ID, "Fuel Ore", "2", "0"); v.Note != "Sold 30 holds of fuel_ore for 1200 credits." {
		t.Fatalf("haul: %q", v.Note)
	}
	if c.g.stored["fuel_ore"] != 0 || c.g.cargo["fuel_ore"] != 0 || c.g.here != 3 {
		t.Fatalf("stored %v cargo %v in %d", c.g.stored, c.g.cargo, c.g.here)
	}
}

// Elsewhere, or with no citadel and nothing stored: neither is offered.
func TestPlanetItemsOnlyWhereTheyWork(t *testing.T) {
	c := play(t, &memStore{})
	atHome(t, c)
	v := c.ready(t)
	for _, id := range []string{"deposit:4:1:Home", "haul:4:1:Home"} {
		if _, ok := item(v, assist.SectionHere, id); ok {
			t.Fatalf("%s offered with no citadel or products", id)
		}
	}
}
