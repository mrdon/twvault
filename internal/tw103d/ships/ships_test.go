package ships

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/mrdon/twvault/internal/game"
)

func stockStats(t *testing.T) []byte {
	t.Helper()
	// SHIPSTAT.DAT as 1.03d writes it after BIGBANG and EXTERN.
	b, err := os.ReadFile(filepath.Join("testdata", "shipstat-bigbang.dat"))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// The Merchant Cruiser's record decodes to what the game's ship catalog
// shows for it.
func TestDecodeStats(t *testing.T) {
	all, err := DecodeStats(stockStats(t))
	if err != nil {
		t.Fatal(err)
	}
	mc := all[1]
	want := Stats{HoldCost: 10000, DriveCost: 1000, ComputerCost: 5300, HullCost: 10000,
		MaxHolds: 75, InitHolds: 20, MaxFighters: 2500, MaxShields: 400, OffenseOdds: 10,
		MaxMines: 50, MaxBeacons: 50, MaxGenesis: 5, LongRange: true, PlanetScan: true, MaxAttack: 1000}
	want.TurnsPerWarp, want.raw = mc.TurnsPerWarp, mc.raw
	if mc != want {
		t.Errorf("Merchant Cruiser = %+v\nwant %+v", mc, want)
	}
	if mc.Price() != 26300 {
		t.Errorf("price %d, the catalog says 26,300", mc.Price())
	}
	if all[2].MaxHolds != 25 || all[6].MaxHolds != 250 {
		t.Errorf("Scout Marauder holds %d, Colonial Transport %d", all[2].MaxHolds, all[6].MaxHolds)
	}
}

func TestEncodeStatsRoundTrip(t *testing.T) {
	b := stockStats(t)
	all, _ := DecodeStats(b)
	got, err := EncodeStats(all)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, b) {
		t.Error("decode then encode changed SHIPSTAT.DAT")
	}
	all[1].MaxFighters = 40000
	if _, err := EncodeStats(all); err == nil {
		t.Error("40,000 fighters encoded into a 16-bit field")
	}
}

func TestScalePrices(t *testing.T) {
	all, _ := DecodeStats(stockStats(t))
	if err := ScalePrices(&all, 50); err != nil {
		t.Fatal(err)
	}
	if p := all[1].Price(); p != 13150 {
		t.Errorf("half-price Merchant Cruiser costs %d", p)
	}
	if all[1].MaxHolds != 75 {
		t.Error("scaling prices changed holds")
	}
	if err := ScalePrices(&all, 5); err == nil {
		t.Error("5% accepted")
	}
}

func TestCheckName(t *testing.T) {
	for _, ok := range []string{"P-51 Mustang", "*** Parachute ***", "Spitfire Mk. V", "Eagle 5"} {
		if err := CheckName(ok); err != nil {
			t.Errorf("%q: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "F/A-18E/F Super Hornet", "~cRed", "Bird (of Prey)", "A, B", " Pad", "Café"} {
		if CheckName(bad) == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

// installed unpacks stock 1.03d (no setup run) and returns its directory.
func installed(t *testing.T) string {
	t.Helper()
	v, err := game.Lookup("1.03d")
	if err != nil {
		t.Fatal(err)
	}
	dirs := game.Dirs{Data: t.TempDir()}
	if err := dirs.Install(v, func(string) {}); err != nil {
		t.Fatal(err)
	}
	return dirs.GameDir(v)
}

func readAll(t *testing.T, dir string) map[string][]byte {
	t.Helper()
	out := map[string][]byte{}
	for _, nt := range nameTables {
		b, err := os.ReadFile(filepath.Join(dir, nt.File))
		if err != nil {
			t.Fatal(err)
		}
		out[nt.File] = b
	}
	return out
}

func TestPatchNames(t *testing.T) {
	dir := installed(t)
	got, err := Names(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got != StockNames {
		t.Fatalf("stock names = %q", got)
	}
	before := readAll(t, dir)

	// Renaming to stock names, or nothing, leaves the programs alone.
	if err := PatchNames(dir, Renames{1: "Merchant Cruiser"}); err != nil {
		t.Fatal(err)
	}
	for f, b := range readAll(t, dir) {
		if !bytes.Equal(b, before[f]) {
			t.Fatalf("%s changed by a no-op rename", f)
		}
	}

	if err := PatchNames(dir, Renames{0: "*** Parachute ***", 1: "AT-6 Texan", 15: "B-29 Superfortress"}); err != nil {
		t.Fatal(err)
	}
	got, _ = Names(dir)
	want := StockNames
	want[0], want[1], want[15] = "*** Parachute ***", "AT-6 Texan", "B-29 Superfortress"
	if got != want {
		t.Errorf("names = %q", got)
	}
	after := readAll(t, dir)
	for _, nt := range nameTables {
		a, b := before[nt.File], after[nt.File]
		if len(a) != len(b) {
			t.Fatalf("%s changed length", nt.File)
		}
		// Only the three slots changed, and each keeps its colour.
		for i := range a {
			inSlot := false
			for _, c := range []int{0, 1, 15} {
				lo := nt.Offset + c*slotSize
				inSlot = inSlot || (i >= lo && i < lo+slotSize)
			}
			if a[i] != b[i] && !inSlot {
				t.Fatalf("%s: byte %#x changed outside the renamed slots", nt.File, i)
			}
		}
		slot := b[nt.Offset+slotSize:]
		if s := string(slot[1 : 1+int(slot[0])]); s != "~cAT-6 Texan~5" {
			t.Errorf("%s slot 1 = %q", nt.File, s)
		}
	}

	// A patched program isn't stock: patches don't stack.
	if err := PatchNames(dir, Renames{2: "Bf 109"}); err == nil {
		t.Error("patched an already patched program")
	}
}

func TestPatchNamesRejects(t *testing.T) {
	dir := installed(t)
	before := readAll(t, dir)
	for _, r := range []Renames{{16: "Ghost"}, {3: "~4Red"}, {2: "A name far too long to fit"}} {
		if err := PatchNames(dir, r); err == nil {
			t.Errorf("%v accepted", r)
		}
	}
	for f, b := range readAll(t, dir) {
		if !bytes.Equal(b, before[f]) {
			t.Errorf("%s changed by a rejected rename", f)
		}
	}
}
