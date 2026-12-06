package goals

import (
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
)

// A raider judges a planet by the fighters it expects to lose: about
// 3.1 per planet fighter in a Merchant Cruiser (odds 1), less in a
// BattleShip (1.6), and 20 per planetary shield.
func TestPlanetCost(t *testing.T) {
	w := world.New()
	pirate, merchant, warlord := agent.Presets["pirate"], agent.Presets["merchant"], agent.Presets["warlord"]
	if !RaidsPlanets(pirate) || !RaidsPlanets(warlord) || RaidsPlanets(merchant) || RaidsPlanets(agent.Presets["baron"]) {
		t.Error("who raids planets")
	}
	if keepsPlanets(pirate) || !keepsPlanets(warlord) {
		t.Error("who keeps them")
	}
	w.Date = time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	pr := &world.Prize{Name: "Bob Home", Known: true, Seen: "2026-12-05", Looked: "2026-12-05", Citadel: 2, Fighters: 1000, Treasury: 1_000_000}
	if c := planetCost(w, pr, false); c != 3100 {
		t.Errorf("cost at odds 1: %d", c)
	}
	w.Ships = map[int]events.ShipSpec{4: {Class: "BattleShip", OffensiveOdds: 1.6}}
	w.Status.ShipType = "BattleShip"
	if c := planetCost(w, pr, false); c != 1938 {
		t.Errorf("cost at odds 1.6: %d", c)
	}
	pr.Shields = 200
	if c := planetCost(w, pr, false); c != 1938+2500 {
		t.Errorf("with shields: %d", c)
	}
	pr.Shields = 0
	figs := 2000
	w.Status.Fighters = &figs
	if takeable(w, pirate, pr) {
		t.Error("2,000 fighters take 1,000 planet fighters at odds 1.6")
	}
	figs = 4000
	if !takeable(w, pirate, pr) {
		t.Error("4,000 fighters can't")
	}
	pr.Treasury = 100_000
	if takeable(w, pirate, pr) {
		t.Error("worth 1,938 fighters for 100,000")
	}
	if !takeable(w, warlord, pr) {
		t.Error("a warlord wants the planet itself")
	}
	pr.Fighters, pr.Treasury, pr.Citadel = 0, 0, 0
	if takeable(w, pirate, pr) {
		t.Error("nothing to take, seen today")
	}
	w.Date = w.Date.AddDate(0, 0, 10)
	if !takeable(w, pirate, pr) {
		t.Error("its owner may have filled it since")
	}
}
