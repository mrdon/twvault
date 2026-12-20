package census

import (
	"compress/gzip"
	"encoding/binary"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// testdata is a registered 1.03d universe played on the emulator: Zed
// Owner banked 54,321 and took 4,321 back, made Zed Home in sector 21,
// built it a level 2 citadel and left 70,000 in its treasury, and
// deployed 60 defensive fighters in 21, 61 offensive in 22 and 62 toll
// in 23; then made Zed Corp and left 65 corporate toll fighters in 26.
// Krell Raider made Krell Corp, banked 11,111, left 63 corporate
// defensive fighters in 24 and 64 personal offensive ones in 25, and
// made Krell World (the corp's) and Krell Own (Krell's) in 25. The game
// records, which hold the registration, are zeroed but for the day.
func open(t *testing.T) *Census {
	t.Helper()
	f, err := os.Open(filepath.Join("testdata", DataFile+".gz"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	bank, err := os.ReadFile(filepath.Join("testdata", BankFile))
	if err != nil {
		t.Fatal(err)
	}
	c, err := ReadGzip(f, bank)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestCensus(t *testing.T) {
	c := open(t)
	if c.Day != 14218 {
		t.Errorf("day = %d", c.Day)
	}
	// Credits and experience as the players' own status showed them;
	// the ship file isn't kept here (TestShips).
	want := []Player{
		{Index: 2, Name: "Zed Owner", BBSName: "Zed Owner", Corp: 2, Credits: 2_830_806, Bank: 50_000, Experience: 25,
			Alignment: 1340, ShipType: -1},
		{Index: 3, Name: "Krell Raider", BBSName: "Krell Raider", Corp: 1, Credits: 4_438_889, Bank: 11_111, Experience: 50,
			Alignment: 353, ShipType: -1},
	}
	if !reflect.DeepEqual(c.Players, want) {
		t.Errorf("players = %+v", c.Players)
	}
	if p, ok := c.Player("KRELL RAIDER"); !ok || p.Index != 3 {
		t.Errorf("by BBS name: %+v %v", p, ok)
	}
	// 986: the Ferrengi's home, owned by no player or corp.
	figs := []Fighters{
		{21, 60, Owner{Player: 2}, "defensive"}, {22, 61, Owner{Player: 2}, "offensive"},
		{23, 62, Owner{Player: 2}, "toll"}, {24, 63, Owner{Corp: 1}, "defensive"},
		{25, 64, Owner{Player: 3}, "offensive"}, {26, 65, Owner{Corp: 2}, "toll"},
		{986, 840, Owner{}, "offensive"},
	}
	if !reflect.DeepEqual(c.Fighters, figs) {
		t.Errorf("fighters = %+v", c.Fighters)
	}
	planets := []Planet{
		{1, "Terra", 1, Owner{}, 0, 0, 1000}, {2, "Ferrengal", 986, Owner{}, 3, 100_000, 1800},
		{3, "Zed Home", 21, Owner{Player: 2}, 2, 70_000, 9000}, {4, "Krell World", 25, Owner{Corp: 1}, 0, 0, 0},
		{5, "Krell Own", 25, Owner{Player: 3}, 0, 0, 0},
	}
	if !reflect.DeepEqual(c.Planets, planets) {
		t.Errorf("planets = %+v", c.Planets)
	}
}

// A citadel level counts once its build's day comes, though the record
// keeps the level before until someone lands.
func TestCitadelBuilding(t *testing.T) {
	f, _ := os.Open(filepath.Join("testdata", DataFile+".gz"))
	defer f.Close()
	z, _ := gzip.NewReader(f)
	data, _ := io.ReadAll(z)
	at := planetsAt + 3*recLen + plBuilt
	for _, c := range []struct{ done, level int }{{14219, 2}, {14218, 3}, {14000, 3}} {
		binary.LittleEndian.PutUint16(data[at:], uint16(c.done))
		cen, err := Parse(data, nil)
		if err != nil {
			t.Fatal(err)
		}
		if got := cen.Planets[2].Citadel; got != c.level {
			t.Errorf("done on day %d: level %d, want %d", c.done, got, c.level)
		}
	}
}

func TestTooShort(t *testing.T) {
	if _, err := Parse(make([]byte, 1000), nil); err == nil {
		t.Error("parsed a short file")
	}
}

// testdata/ships is a registered 1.03d universe played on the emulator
// (December 2026): Zed Owner paid the login tax on 1,500,000 credits
// ("your alignment went up by 100 point(s)") and bought a Constellation
// at the StarDock's shipyard; Krell Raider paid a smaller tax (+13) and
// bought a hit on Zed in the Underground ("went down by 400 point(s)"),
// keeping the Merchant Cruiser. Only credits, sector and turns were
// patched before the sessions.
func TestShips(t *testing.T) {
	f, err := os.Open(filepath.Join("testdata", "ships", DataFile+".gz"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	bank, _ := os.ReadFile(filepath.Join("testdata", "ships", BankFile))
	ships, err := os.ReadFile(filepath.Join("testdata", "ships", ShipFile))
	if err != nil {
		t.Fatal(err)
	}
	c, err := ReadGzip(f, bank)
	if err != nil {
		t.Fatal(err)
	}
	c.Ships(ships)
	got := map[string][2]int{}
	for _, p := range c.Players {
		got[p.BBSName] = [2]int{p.Alignment, p.ShipType}
	}
	want := map[string][2]int{"Zed Owner": {100, 12}, "Krell Raider": {-387, 1}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("alignment, ship type = %v, want %v", got, want)
	}
	c.Ships(nil)
	if c.Players[0].ShipType != -1 {
		t.Errorf("no ship file: %d", c.Players[0].ShipType)
	}
}
