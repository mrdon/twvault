package goals

import (
	"context"
	"testing"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/world"
)

// carlYards is TW Kelvin's Shipyards as Careful Carl read them.
var carlYards = []events.ShipSpec{
	{Number: 1, Class: "Merchant Cruiser", Cost: 26300, HullCost: 10000, DriveCost: 1000, ComputerCost: 5300, MinHolds: 20, MaxHolds: 75, MovesPerDay: 250, MaxFighters: 2500},
	{Number: 2, Class: "Scout Marauder", Cost: 13200, MinHolds: 10, MaxHolds: 25, MovesPerDay: 333, MaxFighters: 250},
}

// carlPodded is Careful Carl the morning after a player destroyed his
// ship: an escape pod (1 hold, 1 fighter, 30 shields, a density
// scanner) with 25 credits, the StarDock known, and the player who
// killed him a threat.
func carlPodded(credits int64) *world.World {
	w := threatened(true)
	w.Ships = map[int]events.ShipSpec{}
	for _, s := range carlYards {
		w.Ships[s.Number] = s
	}
	w.Status.ShipType = "Provornyy *** Escape Pod ***"
	w.Status.Credits = &credits
	holds, fighters, shields, sector := 1, 1, 30, 387
	w.Status.Holds, w.Status.Fighters, w.Status.Shields = &holds, &fighters, &shields
	w.Status.Sector, w.Here, w.Dock = &sector, 387, 387
	w.Status.ShipLimits = &events.ShipLimits{Holds: 5, Fighters: 50, Shields: 50}
	w.Status.Gear = &events.Gear{Scanner: "density"}
	return w
}

// A pod's trade-in buys a Scout Marauder at once: Carl, podded with 25
// credits, was offered 14,202 for the pod, but judged ships by cash
// alone and spent days in it saving 15,200.
func TestPodTradesInAtOnce(t *testing.T) {
	w := carlPodded(25)
	if got := TradeIn(w); got != 14202 {
		t.Errorf("pod trade-in %d, want the 14,202 the Shipyards offered", got)
	}
	p := agent.Presets["careful"]
	if !WantShipyard(w, p) {
		t.Fatal("podded with a Scout in reach: no trip to the Shipyards")
	}
	if s, ok := NextShip(w, p); !ok || s.Class != "Scout Marauder" {
		t.Errorf("next ship %q %v, want a Scout Marauder", s.Class, ok)
	}
	if c := UpgradeCost(w, p); c != 0 {
		t.Errorf("upgrade cost %d with a ship in reach, want 0", c)
	}
	// With nothing it can pay for, the pod saves for the cheapest ship
	// less the trade-in, not its whole price.
	w.Ships = map[int]events.ShipSpec{1: carlYards[0]}
	if c := UpgradeCost(w, p); c <= 0 || c > 26300+2000-14202 {
		t.Errorf("pod's upgrade cost %d, want at most the Cruiser less the trade-in", c)
	}
}

// When the trade-in falls short of what the rival expected, the
// game's "You can not afford it!" sends it to the next best ship on the
// same visit, not out of the Shipyards.
func TestShipyardFallsBackWhenTradeInShort(t *testing.T) {
	w := carlPodded(16000) // a Cruiser by the expected trade-in
	g, r := newShopGame(t, w, func(action string, args map[string]any) ([]map[string]any, map[string]any) {
		if action == "buy_ship" && args["ship"] == "1" {
			return nil, map[string]any{"ok": false, "reason": events.ReasonCredits, "error": "You can not afford it!"}
		}
		if action == "buy_ship" {
			return []map[string]any{status(map[string]any{"ship": "Hull", "ship_type": "Atomo Ind Scout Marauder"})},
				map[string]any{"ok": true, "ship": map[string]any{"class": "Scout Marauder", "cost": 13200, "trade_in": 14202}}
		}
		return nil, nil
	})
	r.P = agent.Presets["careful"]
	ctx := context.Background()
	if s, _ := NextShip(w, r.P); s.Class != "Merchant Cruiser" {
		t.Fatalf("next ship %q, want the Cruiser first", s.Class)
	}
	if st, _ := (&Shipyard{}).Step(ctx, r); st != agent.Running || !w.Refused["Merchant Cruiser"] {
		t.Fatalf("Cruiser refused for credits: %v, refused %v; want running, the Cruiser struck off", st, w.Refused)
	}
	if st, err := (&Shipyard{}).Step(ctx, r); st != agent.Done || err != nil || w.InPod() {
		t.Errorf("second try: %v %v, in %q; want a Scout", st, err, w.Status.ShipType)
	}
	if len(g.sent) != 4 || g.sent[2] != `buy_ship {"name":"Hull","ship":"2"}` {
		t.Errorf("sent %q, want the Cruiser, then the Scout", g.sent)
	}
}
