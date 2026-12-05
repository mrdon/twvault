package twtext

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/mrdon/twvault/internal/events"
)

// The Shipyards' catalogue, examined ship by ship in a registered 1.03d.
func TestShipSpecs(t *testing.T) {
	f, err := os.Open(filepath.Join("testdata", "103d_shipyards.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	d := &Decoder{}
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 1<<20)
	specs := map[int]*events.ShipSpec{}
	for sc.Scan() {
		var tr events.Turn
		if err := json.Unmarshal(sc.Bytes(), &tr); err != nil {
			t.Fatal(err)
		}
		tr.Prompt.Kind = events.ClassifyPrompt(tr.Prompt.Line)
		for _, e := range d.Turn(&tr) {
			if s, ok := e.(*events.ShipSpec); ok {
				specs[s.Number] = s
			}
		}
	}
	if len(specs) != 15 {
		t.Fatalf("%d specs, want 15", len(specs))
	}
	want := events.ShipSpec{Number: 7, Class: "CargoTran", Cost: 59400, HoldCost: 25000, DriveCost: 1000,
		ComputerCost: 4000, HullCost: 29400, MinHolds: 40, MaxHolds: 125, MaxFighters: 400, MaxShields: 800,
		MovesPerDay: 167, OffensiveOdds: 0.8, MaxMines: 1, MaxBeacons: 20, MaxGenesis: 2, FightersPerAttack: 125,
		LongRangeScan: true, PlanetScanner: true}
	got := *specs[7]
	got.L2 = events.L2{}
	if got != want {
		t.Errorf("CargoTran:\n got %+v\nwant %+v", got, want)
	}
	if s := specs[1]; s.Class != "" || s.MaxHolds != 75 || s.MaxFighters != 2500 {
		// The first was examined before any list named it.
		t.Errorf("Merchant Cruiser: %+v", s)
	}
	if s := specs[6]; s.Class != "Colonial Transport" || s.MaxHolds != 250 || s.MovesPerDay != 146 {
		t.Errorf("Colonial Transport: %+v", s)
	}
	if s := specs[5]; !s.TransWarp || s.MaxFighters != 20000 || s.OffensiveOdds != 1.2 {
		t.Errorf("Corporate FlagShip: %+v", s)
	}
}
