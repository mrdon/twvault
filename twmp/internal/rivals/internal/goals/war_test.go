package goals

import (
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
)

var (
	merchant = agent.Presets["merchant"]
	raider   = agent.Presets["raider"]
	pirate   = agent.Presets["pirate"]
)

// warships is the rest of the registered 1.03d catalogue (COMBAT.md).
var warships = []events.ShipSpec{
	{Number: 2, Class: "Scout Marauder", Cost: 13200, MaxHolds: 25, MaxFighters: 250, MaxShields: 100, MovesPerDay: 500, OffensiveOdds: 2.0, FightersPerAttack: 250},
	{Number: 3, Class: "Missile Frigate", Cost: 28800, MaxHolds: 60, MaxFighters: 5000, MaxShields: 400, MovesPerDay: 250, OffensiveOdds: 1.3, FightersPerAttack: 2000},
	{Number: 4, Class: "BattleShip", Cost: 40500, MaxHolds: 80, MaxFighters: 10000, MaxShields: 750, MovesPerDay: 208, OffensiveOdds: 1.6, FightersPerAttack: 3000},
	{Number: 10, Class: "Havoc GunStar", Cost: 29500, MaxHolds: 40, MaxFighters: 3000, MaxShields: 500, MovesPerDay: 313, OffensiveOdds: 1.2, FightersPerAttack: 1500},
	{Number: 11, Class: "StarMaster", Cost: 48000, MaxHolds: 70, MaxFighters: 5000, MaxShields: 1000, MovesPerDay: 333, OffensiveOdds: 1.4, FightersPerAttack: 2000},
}

func warWorld(ship string, credits int64) *world.World {
	w := shipWorld(ship, credits)
	for _, s := range catalogue {
		s.MaxFighters, s.OffensiveOdds, s.FightersPerAttack = 2500, 1.0, 1000
		if s.Class == "Merchant Freighter" {
			s.MaxFighters, s.MaxShields, s.OffensiveOdds, s.FightersPerAttack = 300, 500, 0.8, 100
		}
		w.Ships[s.Number] = s
	}
	for _, s := range warships {
		w.Ships[s.Number] = s
	}
	return w
}

// A merchant still buys the Freighter; a hunter goes to war, a pirate
// sooner than a raider.
func TestHunterShips(t *testing.T) {
	if s, _ := NextShip(warWorld("Merchant Cruiser", 200000), merchant); s.Class != "Merchant Freighter" {
		t.Errorf("merchant buys %q, want Merchant Freighter", s.Class)
	}
	for _, p := range []agent.Persona{raider, pirate} {
		if s, _ := NextShip(warWorld("Merchant Cruiser", 200000), p); s.Class != "StarMaster" {
			t.Errorf("%+v buys %q, want StarMaster", p, s.Class)
		}
	}
	// Short of a StarMaster, a pirate takes the cheap Missile Frigate.
	if s, _ := NextShip(warWorld("Merchant Cruiser", 55000), pirate); s.Class != "Missile Frigate" {
		t.Errorf("a poor pirate buys %q, want Missile Frigate", s.Class)
	}
	if !BestShip(warWorld("StarMaster", 0), raider) {
		t.Error("a StarMaster should be a raider's last ship")
	}
}

// A hunter picks the ship it can beat, never in FedSpace, and prefers
// the trader who hurt it.
func TestPickTarget(t *testing.T) {
	w := warWorld("Corp StarMaster", 0)
	w.Date = mustDate("2026-12-04")
	fighters := 1200
	w.Status.Fighters = &fighters
	w.Dock = 600
	today := "2026-12-04"
	w.Others = map[string]*world.Sighting{
		"Strong":  {Sector: 300, Date: today, Fighters: 2000, ShipType: "Merchant Freighter"},
		"Fed":     {Sector: 5, Date: today, Fighters: 10, ShipType: "Merchant Freighter"},
		"Dock":    {Sector: 600, Date: today, Fighters: 10, ShipType: "Merchant Freighter"},
		"Old":     {Sector: 301, Date: "2026-11-01", Fighters: 10, ShipType: "Merchant Freighter"},
		"Weak":    {Sector: 302, Date: today, Fighters: 300, ShipType: "Merchant Freighter"},
		"Enemy":   {Sector: 303, Date: today, Fighters: 300, ShipType: "Merchant Freighter"},
		"InAPod":  {Sector: 304, Date: today, Fighters: 0, ShipType: "Escape Pod"},
		"Guarded": {Sector: 305, Date: today, Fighters: 0, ShipType: "Merchant Freighter"},
	}
	w.Guards = map[int]world.Guard{305: {Owner: "Guarded", Count: 400}}
	exp := 5000
	w.Ranks = map[string]events.Ranked{"Weak": {Name: "Weak", Experience: &exp}} // richer-looking
	r := &agent.Rival{W: w, Logf: t.Logf}
	tried := map[string]bool{}
	if got, _ := pickTarget(r, tried, ""); got == nil || got.Name != "Weak" {
		t.Fatalf("picked %+v, want Weak", got)
	}
	w.Grudges = map[string]*world.Grudge{"Enemy": {Weight: 3, Date: today}}
	if got, _ := pickTarget(r, map[string]bool{}, ""); got == nil || got.Name != "Enemy" {
		t.Fatalf("picked %+v, want Enemy (a grudge)", got)
	}
	if !tried["Strong"] || !tried["Guarded"] {
		t.Errorf("too strong targets not set aside: %v", tried)
	}
}

func mustDate(s string) time.Time {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return t
}
