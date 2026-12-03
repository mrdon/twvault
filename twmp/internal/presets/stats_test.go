package presets

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mrdon/twvault/internal/tw103d/ships"
)

// readShips reads testdata/<name>, GOLD\SHIPD.DAT copied out of a real
// archive from classictw.com, through a .twa like the one it came in.
func readShips(t *testing.T, name string) *Archive {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	a, err := ReadArchive(bytes.NewReader(archive(t,
		[2]string{`[GAMEDIR]\GAMESTAT.LST`, gameStat},
		[2]string{`[GAMEDIR]\GOLD\SHIPD.DAT`, string(b)})))
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// Funsville (attachment 1328, 382-byte records) left TW3's ships stock:
// they decode to TW3's catalog values.
func TestDecodeStockShips(t *testing.T) {
	a := readShips(t, "funsville-shipd.dat")
	if len(a.Ships) != 26 {
		t.Fatalf("%d ship types", len(a.Ships))
	}
	mc := a.Ships[1]
	want := ShipType{Name: "Merchant Cruiser", Costs: [4]int{10000, 1000, 20300, 10000}, MaxHolds: 75, InitHolds: 20,
		TurnsPerWarp: 3, MaxFighters: 2500, MaxShields: 400, OffenseOdds: 10, MaxMines: 50, MaxBeacons: 50,
		MaxGenesis: 5, MaxAttack: 750, LongRange: true, PlanetScan: true}
	if mc != want {
		t.Errorf("Merchant Cruiser = %+v\nwant %+v", mc, want)
	}
	iss := a.Ships[9]
	if iss.Name != "Imperial StarShip" || iss.MaxFighters != 50000 || iss.MaxShields != 2000 ||
		iss.OffenseOdds != 15 || iss.MaxPhotons != 5 || !iss.TransWarp {
		t.Errorf("Imperial StarShip = %+v", iss)
	}
	// TW3 kept 1.03d's fitments: TransWarp on the FlagShip, StarShip and
	// GunStar; no planet scanner on the Pod, Frigate, GunStar or Sentinel.
	stock := ships.Stock()
	for c := range ships.Classes {
		s := a.Ships[c]
		if s.TransWarp != stock[c].TransWarp || s.PlanetScan != stock[c].PlanetScan ||
			s.MaxMines != stock[c].MaxMines || s.MaxBeacons != stock[c].MaxBeacons || s.OffenseOdds != stock[c].OffenseOdds {
			t.Errorf("%s: %+v differs from 1.03d's %+v", s.Name, s, stock[c].Class())
		}
	}
}

// tw3Stock is Funsville's ships, field for field.
func TestTW3Stock(t *testing.T) {
	a := readShips(t, "funsville-shipd.dat")
	for c, want := range tw3Stock {
		got := a.Ships[c]
		got.Name = ""
		if got != want {
			t.Errorf("class %d: %+v\nwant %+v", c, got, want)
		}
	}
}

// Funsville left TW3's ships alone, so 1.03d keeps its own.
func TestStockEditCarriesNoStats(t *testing.T) {
	r := Map(readShips(t, "funsville-shipd.dat"), nil)
	if r.StatsCarried || len(r.StatNotes) != 0 || r.TurnsChanged || r.Stats != ships.StockClasses() {
		t.Errorf("carried %v, notes %q", r.StatsCarried, r.StatNotes)
	}
	for _, d := range r.DroppedSummary() {
		if strings.Contains(d, "ship") && !strings.Contains(d, "ship types") {
			t.Errorf("dropped %q", d)
		}
	}
}

// The WWII edit (attachment 99, 346-byte records) reworked its ships:
// what it changed from TW3's stock reaches 1.03d, cut to fit, with a
// note for each cut; what it left alone stays 1.03d's.
func TestMapEditedShips(t *testing.T) {
	a := readShips(t, "ww2-shipd.dat")
	r := Map(a, nil)
	if !r.StatsCarried || !r.TurnsChanged {
		t.Fatalf("carried %v, turns changed %v", r.StatsCarried, r.TurnsChanged)
	}
	stock := ships.StockClasses()
	// The AT-6 Texan (Merchant Cruiser's slot) changed only its starting
	// holds (20 to 30) and fighters per attack (750 to 1,250); the rest,
	// price included, is 1.03d's Merchant Cruiser.
	want := stock[1]
	want.InitHolds, want.MaxAttack = 30, 1250
	if r.Stats[1] != want {
		t.Errorf("AT-6 Texan = %+v\nwant %+v", r.Stats[1], want)
	}
	// The Bf 109 (Missile Frigate's slot) costs 140,000 against TW3's
	// 100,800: the same share of 1.03d's 28,800 is 40,000.
	if p := r.Stats[3].Price(); p != 40000 {
		t.Errorf("Bf 109 price %d", p)
	}
	if r.Stats[5].MaxFighters != ships.MaxStat {
		t.Errorf("P-51 fighters %d", r.Stats[5].MaxFighters)
	}
	// Classes it left alone (the Colonial Transport, CargoTran, ...).
	for _, c := range []int{6, 7, 8, 11, 13, 14, 15} {
		if r.Stats[c] != stock[c] {
			t.Errorf("untouched %s = %+v", ships.StockNames[c], r.Stats[c])
		}
	}
	for _, n := range []string{
		"Ship prices: scaled from TradeWars 3's stock prices to 1.03d's",
		"P-51 Mustang maximum fighters: 40,000 became 32,767, the most 1.03d allows",
		"P-38 Lightning price: 145,017 at 1.03d's prices became 131,068, the most 1.03d allows",
	} {
		if !slices.Contains(r.StatNotes, n) {
			t.Errorf("no note %q in %q", n, r.StatNotes)
		}
	}
	for c, cs := range r.Stats {
		if err := cs.Check(); err != nil {
			t.Errorf("class %d: %v", c, err)
		}
	}
}

// A cost over 16 bits spills into the others, so the price survives.
func TestFitCosts(t *testing.T) {
	got, price, ok := fitCosts([4]int{6000, 1000, 82800, 11000})
	if !ok || price != 100800 || got[0]+got[1]+got[2]+got[3] != 100800 {
		t.Fatalf("fitCosts = %v %d %v", got, price, ok)
	}
	for _, c := range got {
		if c > ships.MaxStat {
			t.Errorf("cost %d over 16 bits", c)
		}
	}
	if got, _, ok := fitCosts([4]int{23000, 10000, 231000, 65000}); ok || got != [4]int{32767, 32767, 32767, 32767} {
		t.Errorf("Imperial StarShip costs = %v %v", got, ok)
	}
}

// Classes an edit left unused keep 1.03d's stats.
func TestUnusedClassesKeepStock(t *testing.T) {
	types := []ShipType{{Name: "n/a", MaxHolds: 9}, {Name: "Alien Derelict 1", MaxHolds: 1}}
	r := shipStats(types, nil)
	if r.Carried || len(r.Notes) != 0 || r.Stats != ships.StockClasses() {
		t.Errorf("carried %v, notes %q", r.Carried, r.Notes)
	}
}
