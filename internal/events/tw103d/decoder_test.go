package tw103d

import (
	"bufio"
	"encoding/hex"
	"os"
	"strings"
	"testing"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/internal/tw103d/ships"
)

// records returns testdata/player_records.hex: a game record, then the
// player Tester's record as it changed through a real session.
func records(t *testing.T) [][]byte { return hexRecords(t, "player_records.hex", recLen) }

// hexRecords reads a testdata file of records in hex, one to a line.
func hexRecords(t *testing.T, name string, size int) [][]byte {
	t.Helper()
	f, err := os.Open("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out [][]byte
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 1<<16)
	for sc.Scan() {
		if l := sc.Text(); l != "" && !strings.HasPrefix(l, "#") {
			b, err := hex.DecodeString(l)
			if err != nil || len(b) != size {
				t.Fatalf("bad record %q", l)
			}
			out = append(out, b)
		}
	}
	return out
}

func TestStatus(t *testing.T) {
	recs := records(t)
	// The values the info display showed at the same points.
	first, last := Status(recs[1]), Status(recs[len(recs)-1])
	check := func(what string, got, want int) {
		t.Helper()
		if got != want {
			t.Errorf("%s = %d, want %d", what, got, want)
		}
	}
	if first.Trader != "Tester" {
		t.Errorf("trader = %q", first.Trader)
	}
	check("first sector", *first.Sector, 2)
	check("first turns", *first.Turns, 59)
	check("first credits", int(*first.Credits), 300)
	check("first holds", *first.Holds, 20)
	check("first fighters", *first.Fighters, 30)
	check("sector", *last.Sector, 1)
	check("turns", *last.Turns, 52)
	check("credits", int(*last.Credits), 159)
	check("fuel ore", last.Cargo.FuelOre, 5)
	check("organics", last.Cargo.Organics, 3)
	check("equipment", last.Cargo.Equipment, 1)
	check("colonists", *last.Colonists, 2)
	check("empty", *last.HoldsEmpty, 9)
	check("experience", *last.Experience, 1)
	check("alignment", *last.Alignment, 0)
}

func TestPatchedFields(t *testing.T) {
	// Fields mapped by patching the record and reading the info display:
	// Times Blown Up 11, Corp # 13, Alignment=-123.
	rec := append([]byte(nil), records(t)[1]...)
	rec[offBlownUp], rec[offCorp] = 11, 13
	rec[offAlignment], rec[offAlignment+1] = 0x85, 0xFF
	s := Status(rec)
	if *s.TimesBlownUp != 11 || *s.Corp != 13 || *s.Alignment != -123 {
		t.Errorf("status = %+v", s)
	}
}

func TestFindsOwnRecordOnly(t *testing.T) {
	recs := records(t)
	other := append([]byte(nil), recs[1]...)
	copy(other[offBBSName:], "\x05Other")
	copy(other[offName:], "\x05Other")
	other[offSector] = 77
	// The login scan reads every player record at once: the game
	// record at 126, the player at 252, another at 378.
	scan := append(append(append([]byte(nil), recs[0]...), recs[1]...), other...)

	d := New("tester")
	d.File(events.FileOp{Name: `C:\TW\TWDATA.DAT`, Off: 126, Data: scan})
	evs := d.Turn(&events.Turn{})
	if len(evs) != 1 {
		t.Fatalf("events = %+v", evs)
	}
	s := evs[0].(*events.Status)
	if *s.Sector != 2 || s.Source != events.SourceFile {
		t.Errorf("status = %+v", s)
	}
	// Another player's record changing is not reported, nor is an
	// unchanged record of one's own.
	d.File(events.FileOp{Write: true, Name: "TWDATA.DAT", Off: 378, Data: other})
	d.File(events.FileOp{Name: "TWDATA.DAT", Off: 252, Data: recs[1]})
	if evs := d.Turn(&events.Turn{}); len(evs) != 0 {
		t.Errorf("unchanged: events = %+v", evs)
	}
	d.File(events.FileOp{Write: true, Name: "TWDATA.DAT", Off: 252, Data: recs[2]})
	if evs := d.Turn(&events.Turn{}); len(evs) != 1 || *evs[0].(*events.Status).Sector != 9 {
		t.Errorf("moved: events = %+v", evs)
	}
}

func TestGear(t *testing.T) {
	ships := hexRecords(t, "ship_records.hex", shipLen)
	// What the info display showed after the last purchase.
	want := events.Gear{Mines: 3, Beacons: 2, GenesisTorpedoes: 1, EtherProbes: 4,
		AtomicDetonators: 1, Corbomite: 1, Cloaks: 1, MineDisruptors: 2, Scanner: "holo",
		PsychicProbe: true, PlanetScanner: true}
	if g := Gear(ships[len(ships)-1]); *g != want {
		t.Errorf("gear = %+v, want %+v", *g, want)
	}
	if g := Gear(ships[0]); g.Scanner != "density" || g.Cloaks != 0 {
		t.Errorf("first gear = %+v", *g)
	}
}

func TestOwnShipOnly(t *testing.T) {
	recs, ships := records(t), hexRecords(t, "ship_records.hex", shipLen)
	d := New("tester")
	// Ship records before the player's record is known are not theirs
	// to keep.
	d.File(events.FileOp{Name: "SHIPFILE.DAT", Off: 230, Data: ships[0]})
	d.File(events.FileOp{Name: "TWDATA.DAT", Off: 252, Data: recs[1]})
	if s := d.Turn(&events.Turn{})[0].(*events.Status); s.Gear != nil {
		t.Errorf("gear before the ship was read: %+v", s.Gear)
	}
	// The player at 252 (index 2) has the ship at 2*115; the next ship
	// is another player's.
	other := append([]byte(nil), ships[0]...)
	other[offShipMines] = 99
	file := append(append(make([]byte, 230), ships[len(ships)-1]...), other...)
	d.File(events.FileOp{Name: "SHIPFILE.DAT", Off: 0, Data: file})
	s := d.Turn(&events.Turn{})[0].(*events.Status)
	if s.Gear == nil || s.Gear.Mines != 3 || *s.Shields != 0 {
		t.Errorf("status = %+v, gear %+v", s, s.Gear)
	}
}

// The status carries the limits of the player's class: the ship record
// says the class, SHIPSTAT.DAT (read whole when the game starts) its
// stats. A Merchant Cruiser's are what its prompts said: "can support
// up to 2,500 Fighters", shields "(Max 400)", "(0 to 1000)" fighters an
// attack.
func TestShipLimits(t *testing.T) {
	stat, err := ships.EncodeStats(ships.Stock())
	if err != nil {
		t.Fatal(err)
	}
	d := New("tester")
	// A record at a time, as the game reads it.
	for o := 0; o < len(stat); o += 45 {
		d.File(events.FileOp{Name: `C:\TW\SHIPSTAT.DAT`, Off: int64(o), Data: stat[o : o+45]})
	}
	d.File(events.FileOp{Name: "TWDATA.DAT", Off: 252, Data: records(t)[1]})
	d.File(events.FileOp{Name: "SHIPFILE.DAT", Off: 230, Data: hexRecords(t, "ship_records.hex", shipLen)[0]})
	s := d.Turn(&events.Turn{})[0].(*events.Status)
	want := events.ShipLimits{Holds: 75, Fighters: 2500, Shields: 400, Mines: 50, Beacons: 50,
		GenesisTorpedoes: 5, FightersPerAttack: 1000, HoloScanner: true, PlanetScanner: true}
	if s.ShipLimits == nil || *s.ShipLimits != want {
		t.Errorf("limits = %+v, want %+v", s.ShipLimits, want)
	}
}

// A trader asleep in a citadel overnight: 1.03d records the planet's
// sector plus 1,000 (1400 for sector 400, measured on registered 1.03d
// in December 2026); the status gives the sector.
func TestStatusInCitadel(t *testing.T) {
	rec := append([]byte(nil), records(t)[1]...)
	rec[offSector], rec[offSector+1] = 1400&0xff, 1400>>8
	if s := Status(rec); *s.Sector != 400 {
		t.Errorf("sector = %d, want 400", *s.Sector)
	}
}
