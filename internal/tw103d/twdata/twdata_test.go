package twdata

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"encoding/hex"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The fixtures are files and records captured from real games on the
// emulator, kept beside the packages that first read them.
const (
	censusData = "../census/testdata/" + DataFile + ".gz"
	censusBank = "../census/testdata/" + BankFile
	settingsTD = "../settings/testdata"
	stockStats = "../ships/stock.dat"
	decoderTD  = "../../events/tw103d/testdata"
)

func readFile(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func universe(t *testing.T) []byte {
	t.Helper()
	f, err := os.Open(censusData)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	b, err := io.ReadAll(z)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// hexRecords reads records in hex, one to a line, # for comments.
func hexRecords(t *testing.T, name string) [][]byte {
	t.Helper()
	var out [][]byte
	sc := bufio.NewScanner(bytes.NewReader(readFile(t, filepath.Join(decoderTD, name))))
	sc.Buffer(nil, 1<<16)
	for sc.Scan() {
		if l := sc.Text(); l != "" && !strings.HasPrefix(l, "#") {
			b, err := hex.DecodeString(l)
			if err != nil {
				t.Fatal(err)
			}
			out = append(out, b)
		}
	}
	return out
}

// roundTrip decodes and re-encodes every record of k in file, and
// checks the bytes come back as they were.
func roundTrip[R any](t *testing.T, name string, k Kind[R], file []byte) []R {
	t.Helper()
	all := k.All(file)
	if len(all) != k.Count() {
		t.Fatalf("%s: %d records, want %d", name, len(all), k.Count())
	}
	for i, r := range all {
		n := k.First + i
		got, err := k.Encode(r)
		if err != nil {
			t.Fatalf("%s %d: %v", name, n, err)
		}
		if !bytes.Equal(got, k.Bytes(file, n)) {
			t.Errorf("%s %d: decode then encode changed the record", name, n)
		}
	}
	return all
}

// A captured universe: every record decodes and encodes back to the
// bytes the game wrote, and decodes to what the game showed (as the
// census's tests describe the universe).
func TestUniverseRoundTrip(t *testing.T) {
	data := universe(t)
	games := roundTrip(t, "game", Games, data)
	if games[0].Day != 14218 {
		t.Errorf("day = %d", games[0].Day)
	}
	players := roundTrip(t, "player", Players, data)
	if p := players[0]; p.Name != "Zed Owner" || p.BBSName != "Zed Owner" || p.Corp != 2 ||
		Credits(p.Credits) != 2_830_806 || p.Experience != 25 {
		t.Errorf("player 2 = %+v", p)
	}
	sectors := roundTrip(t, "sector", Sectors, data)
	if s := sectors[21-1]; s.Fighters != 60 || s.Owner != (Owner{Player: 2}) || s.Mode != Defensive {
		t.Errorf("sector 21 = %+v", s)
	}
	if s := sectors[26-1]; s.Owner != (Owner{Corp: 2}) || s.Mode.String() != "toll" {
		t.Errorf("sector 26 = %+v", s)
	}
	planets := roundTrip(t, "planet", Planets, data)
	if p := planets[3-1]; p.Name != "Zed Home" || p.Sector != 21 || p.Level(games[0].Day) != 2 ||
		Credits(p.Treasury) != 70_000 || p.Owner != (Owner{Player: 2}) || p.Workers != [3]int{3000, 3000, 3000} {
		t.Errorf("planet 3 = %+v", p)
	}
	if planets[MaxPlanets-1].Used() {
		t.Error("the last planet record is in use")
	}
	bank := roundTrip(t, "account", Bank, readFile(t, censusBank))
	if Credits(bank[2-Bank.First]) != 50_000 {
		t.Errorf("player 2's account = %v", bank[2-Bank.First])
	}
}

// The Ferrengi own their home's fighters as -1, which decodes to no
// owner; encoding keeps the number unless the owner changes.
func TestOwnerNumbers(t *testing.T) {
	data := universe(t)
	s, _ := Sectors.At(data, 986)
	if s.Owner != (Owner{}) || Int16(s.raw[:], SectorOwner) != -1 {
		t.Fatalf("Ferrengi home = %+v", s)
	}
	for _, c := range []struct {
		o    Owner
		want int
	}{{Owner{}, -1}, {Owner{Player: 3}, 3}, {Owner{Corp: 1}, -11}} {
		s.Owner = c.o
		b, err := s.Encode()
		if err != nil || Int16(b, SectorOwner) != c.want || DecodeSector(b).Owner != c.o {
			t.Errorf("%+v stored as %d, want %d (%v)", c.o, Int16(b, SectorOwner), c.want, err)
		}
	}
}

// The general records TEDIT made and showed (package settings' tests)
// round-trip.
func TestGameRoundTrip(t *testing.T) {
	for _, name := range []string{"bigbang.gen", "tedit-screen1.gen", "screen2-patched.gen", "more-patched.gen"} {
		b := readFile(t, filepath.Join(settingsTD, name))
		roundTrip(t, name, Games, b)
	}
	g := DecodeGame(readFile(t, filepath.Join(settingsTD, "more-patched.gen")))
	if g.MaxCorpMembers != 7 || g.MaxPlanetsSector != 9 || g.ColonistRegen != 751 ||
		g.FedSpaceShipLimit != 17 || g.PhotonDuration != 13 || g.StarDock < 1 || g.StarDock > MaxSectors {
		t.Errorf("more-patched = %+v", g)
	}
	g.TurnsPerDay = -40000
	if _, err := g.Encode(); err == nil {
		t.Error("encoded -40,000 into a Pascal integer")
	}
}

// A real session's records of the player Tester and their ship.
func TestPlayerAndShipRoundTrip(t *testing.T) {
	recs := hexRecords(t, "player_records.hex")
	for i, r := range recs[1:] {
		p := DecodePlayer(r)
		got, err := p.Encode()
		if err != nil || !bytes.Equal(got, r) {
			t.Errorf("player record %d: %v", i, err)
		}
	}
	last := DecodePlayer(recs[len(recs)-1])
	if last.Name != "Tester" || last.InSector() != 1 || last.Turns != 52 || int(last.Credits) != 159 ||
		last.FuelOre != 5 || last.Colonists != 2 || last.LastOn != 14215 || last.KilledBy != 0 || last.Active != 1 {
		t.Errorf("last = %+v", last)
	}
	// The login bookkeeping round-trips on its own bytes.
	day := last
	day.LastOn, day.KilledBy, day.Active = 14216, 3, 0
	b, err := day.Encode()
	if err != nil {
		t.Fatal(err)
	}
	if Word(b, PlayerLastOn) != 14216 || Word(b, PlayerKilledBy) != 3 || Word(b, PlayerActive) != 0 {
		t.Errorf("encoded % x", b[PlayerLastOn:PlayerTurns])
	}
	if p := DecodePlayer(b); p.LastOn != 14216 || p.KilledBy != 3 || p.Active != 0 || p.Turns != 52 || p.Name != "Tester" {
		t.Errorf("decoded %+v", p)
	}
	// Changed fields are written; the rest stays.
	last.Credits, last.Sector, last.Name = 123_456.5, 1400, "Renamed"
	b, err = last.Encode()
	if err != nil {
		t.Fatal(err)
	}
	if p := DecodePlayer(b); p.Credits != 123_456.5 || p.InSector() != 400 || p.Name != "Renamed" ||
		p.BBSName != last.BBSName || p.Turns != 52 {
		t.Errorf("after changes = %+v", p)
	}
	last.Name = strings.Repeat("x", NameMax+1)
	if _, err := last.Encode(); err == nil {
		t.Error("encoded a name longer than String[41]")
	}
	for i, r := range hexRecords(t, "ship_records.hex") {
		got, err := DecodeShip(r).Encode()
		if err != nil || !bytes.Equal(got, r) {
			t.Errorf("ship record %d: %v", i, err)
		}
	}
}

// SHIPSTAT.DAT as BIGBANG and EXTERN write it.
func TestShipClassesRoundTrip(t *testing.T) {
	b := readFile(t, stockStats)
	all := roundTrip(t, "class", ShipClasses, b)
	if mc := all[1]; mc.Price() != 26_300 || mc.MaxFighters != 2500 || !mc.PlanetScan || mc.TransWarp {
		t.Errorf("Merchant Cruiser = %+v", mc)
	}
	// Each ship's share of the base day.
	for class, want := range map[int]float64{1: 1, 2: 2, 6: 0.5833} {
		if got := all[class].DayShare(); math.Abs(got-want) > 1e-4 {
			t.Errorf("class %d: day share %v, want %v", class, got, want)
		}
	}
	st, err := DecodeStats(b)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := EncodeStats(st); err != nil || !bytes.Equal(got, b) {
		t.Errorf("EncodeStats changed the file: %v", err)
	}
	if _, err := DecodeStats(b[:StatsSize-1]); err == nil {
		t.Error("decoded a short file")
	}
}

// Real48s encode back to themselves, fractions and all.
func TestPutReal48(t *testing.T) {
	for _, v := range []float64{300, 159, 1, -1, 0.5, 2_830_806.25, 1e9, -54_321} {
		b := make([]byte, Real48Size)
		putReal48(b, v)
		if got := Real48(b); got != v {
			t.Errorf("%v came back %v (% x)", v, got, b)
		}
	}
	// A zero with leftovers stays as stored.
	b := []byte{0, 1, 2, 3, 4, 5}
	putReal48(b, 0)
	if !bytes.Equal(b, []byte{0, 1, 2, 3, 4, 5}) {
		t.Errorf("zero rewritten: % x", b)
	}
}

// Read and Write touch one record of a file in a game directory.
func TestReadWriteRecord(t *testing.T) {
	dir := t.TempDir()
	data := universe(t)
	if err := os.WriteFile(filepath.Join(dir, DataFile), data, 0o644); err != nil {
		t.Fatal(err)
	}
	p, err := Players.Read(dir, 3)
	if err != nil || p.Name != "Krell Raider" {
		t.Fatalf("player 3 = %+v %v", p, err)
	}
	p.Experience = 999
	if err := Players.Write(dir, 3, p); err != nil {
		t.Fatal(err)
	}
	after := readFile(t, filepath.Join(dir, DataFile))
	o := Players.Offset(3)
	if !bytes.Equal(after[:o], data[:o]) || !bytes.Equal(after[o+RecordSize:], data[o+RecordSize:]) {
		t.Error("Write touched other records")
	}
	all, err := Players.ReadAll(dir)
	if err != nil || all[3-Players.First].Experience != 999 {
		t.Errorf("read back: %v", err)
	}
	if _, err := Planets.Read(t.TempDir(), 1); err == nil {
		t.Error("read a record from a missing file")
	}
	if n, ok := Sectors.Index(Sectors.Offset(7)); !ok || n != 7 {
		t.Errorf("index of sector 7's offset = %d %v", n, ok)
	}
	if _, ok := Players.Index(RecordSize); ok {
		t.Error("the second game record is a player's")
	}
}
