package goals

import (
	"context"
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/knobs"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
)

// vaultWorld is a merchant with one level 2 planet holding treasury
// and fighters, its display from today.
func vaultWorld(treasury int64, fighters int) (*world.World, *world.Planet) {
	w := world.New()
	w.Date = time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	today := w.Date.Format(time.DateOnly)
	pl := &world.Planet{Number: 3, Sector: 11, Name: "Oro Prime", Citadel: 2, Treasury: treasury, Fighters: fighters, Seen: today}
	w.Estate.Planets = []*world.Planet{pl}
	w.Prices = map[string]int{"fighters": 165, "shields": 200}
	return w, pl
}

// A fat treasury with a known raider about wants the raider's fighters
// on guard, at most VaultGuardSpend percent of it in fighters; a small
// one, or none known, wants nothing, and a hunter keeps its own.
func TestVaultWant(t *testing.T) {
	merchant := agent.Presets["merchant"]
	w, pl := vaultWorld(1_760_000, 522)
	if n, who := vaultWant(w, merchant, pl); n != 0 || who != "" {
		t.Errorf("no raider known: want %d (%s)", n, who)
	}
	w.Standings = map[string]*world.Standing{"Tess": {Alignment: -40}}
	w.Armed = map[string]*world.Armed{"Tess": {Fighters: 3524, Date: w.Date.Format(time.DateOnly)}}
	w.Armed["Tess"].Fighters = 2000
	guard := 2000 * knobs.K.VaultGuardShare / 100
	if n, who := vaultWant(w, merchant, pl); n != guard || who != "Tess" {
		t.Errorf("an evil pirate seen with 2000: want %d (%s), not %d", n, who, guard)
	}
	if v, short, _ := vaultShort(w, merchant); v != pl || short != guard-522 {
		t.Errorf("short %d", short)
	}
	w.Armed["Tess"].Fighters = 9000
	if n, _ := vaultWant(w, merchant, pl); n != 1_760_000*40/100/165 {
		t.Errorf("9000 fighters: want %d, capped at 40%% of the treasury", n)
	}
	if n, _ := vaultWant(w, agent.Presets["pirate"], pl); n != 0 {
		t.Errorf("a hunter: want %d", n)
	}
	pl.Treasury = 900_000
	if n, _ := vaultWant(w, merchant, pl); n != 0 {
		t.Errorf("under VaultThreatAt: want %d", n)
	}
}

// No sleeping on a planet a raider landed on lately; later, only once
// its guard is met.
func TestSleepsOn(t *testing.T) {
	merchant := agent.Presets["merchant"]
	w, pl := vaultWorld(1_760_000, 522)
	if !sleepsOn(w, merchant, pl) {
		t.Fatal("never raided: no bed")
	}
	w.Raids = map[string]*world.Raid{"Oro Prime": {Who: "Tess", Date: w.Date.AddDate(0, 0, -1).Format(time.DateOnly)}}
	if sleepsOn(w, merchant, pl) || Bed(w, merchant) != nil {
		t.Error("raided yesterday: slept on")
	}
	w.Raids["Oro Prime"].Date = w.Date.AddDate(0, 0, -5).Format(time.DateOnly)
	w.Standings = map[string]*world.Standing{"Tess": {Alignment: -40}}
	if sleepsOn(w, merchant, pl) {
		t.Error("raided 5 days ago, guard short: slept on")
	}
	pl.Fighters = knobs.K.WrongedThreat * knobs.K.VaultGuardShare / 100
	if !sleepsOn(w, merchant, pl) {
		t.Error("raided 5 days ago, guard met: no bed")
	}
	w.Raids = nil
	pl.Fighters = 522
	if sleepsOn(w, merchant, pl) {
		t.Error("never raided, a raider known, guard short: slept on")
	}
}

// Hit lately, a trader buys shields to its floor with what it can
// spare, keeping a load's worth; unhit, or a hunter, it doesn't.
func TestWantArmour(t *testing.T) {
	merchant := agent.Presets["merchant"]
	w := world.New()
	w.Date = time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	credits, holds, shields := int64(80_000), 60, 0
	w.Status.Credits, w.Status.Holds, w.Status.Shields = &credits, &holds, &shields
	w.Status.ShipLimits = &events.ShipLimits{Shields: 400, Fighters: 300, Holds: 60}
	w.Prices = map[string]int{"shields": 200}
	w.Sectors[1] = &events.Sector{SectorView: events.SectorView{Sector: 1, Port: &events.PortSummary{Class: 0}}}
	w.Here = 1
	w.HeedScars = true
	if WantArmour(w, merchant) {
		t.Fatal("never hit: armour")
	}
	w.Wrecks = []string{w.Date.Format(time.DateOnly), w.Date.Format(time.DateOnly)}
	if !WantArmour(w, merchant) || armourBuy(w, merchant) != shieldFloor(merchant) {
		t.Errorf("shaken: want %v, buy %d (floor %d)", WantArmour(w, merchant), armourBuy(w, merchant), shieldFloor(merchant))
	}
	if WantArmour(w, agent.Presets["pirate"]) {
		t.Error("a hunter armours")
	}
	credits = 20_000
	if n := armourBuy(w, merchant); n != (20_000-60*60-1000)/240 {
		t.Errorf("20,000 aboard: buy %d, want what a load leaves", n)
	}
}

// Shaken, a trader ranks the nearest pair first, however much a pair
// further off pays, and keeps to it.
func TestShakenSafestPair(t *testing.T) {
	full := []events.Product{{Product: "fuel_ore", Amount: 3000, Percent: 100}, {Product: "organics", Amount: 3000, Percent: 100}, {Product: "equipment", Amount: 3000, Percent: 100}}
	thin := []events.Product{{Product: "fuel_ore", Amount: 1200, Percent: 60}, {Product: "organics", Amount: 1200, Percent: 60}, {Product: "equipment", Amount: 1200, Percent: 60}}
	w := marketWorld(thin, thin)
	w.Date = time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	w.Ports[5] = &world.PortInfo{Sector: 5, Trade: "BBS", Report: full}
	w.Ports[6] = &world.PortInfo{Sector: 6, Trade: "SSB", Report: full}
	for s, warps := range map[int][]int{1: {2, 3}, 2: {1}, 3: {1, 4}, 4: {3, 5}, 5: {4, 6}, 6: {5}} {
		w.Sectors[s] = &events.Sector{SectorView: events.SectorView{Sector: s}, Warps: warps}
	}
	w.Here = 1
	r := &agent.Rival{W: w, P: agent.Presets["merchant"], Logf: t.Logf}
	if opts := options(r, 1); len(opts) < 2 || opts[0].Buy != 5 {
		t.Fatalf("calm: options %+v, want the full ports' pair first", opts)
	}
	today := w.Date.Format(time.DateOnly)
	w.Wrecks = []string{today, today}
	if opts := options(r, 1); len(opts) < 2 || opts[0].Buy != 1 {
		t.Fatalf("shaken: options %+v, want the pair here first", opts)
	}
	g := &Trade{}
	if !g.choose(context.Background(), r, true) || g.pair.Buy != 1 || g.better(r) {
		t.Errorf("shaken: chose %+v, better %v", g.pair, g.better(r))
	}
}
