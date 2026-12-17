package presets

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/mrdon/twvault/internal/tw103d/settings"
	"github.com/mrdon/twvault/internal/tw103d/ships"
)

// gameStat is an excerpt of GAMESTAT.LST from the ICE 2010 archive
// (attachment 120 on classictw.com), with "Allow Aliases" and an
// unlimited turn base added to cover those paths.
const gameStat = "[Version]\r\nMajor Version=3\r\n[General Info]\r\nShow Stardock=True\r\n" +
	"Turn Base=Unlimited\r\nTime Online=Unlimited\r\n[Startup]\r\nInitial Fighters=99\r\n" +
	"Initial Credits=35000\r\nInitial Holds=30\r\n[Settings]\r\nDays Til Deletion=255 Days\r\n" +
	"Colonist Regen Rate=65535\r\nMax Planet Sector=5\r\nMax Corp Members=15\r\n" +
	"FedSpace Ship Limit=0\r\nPhoton Missile Duration=2 Sec\r\nAllow Aliases=False\r\n" +
	"[Costs]\r\nGenesis Torpedo=20,000 cr\r\n[Universe]\r\nSectors=12000\r\n"

// archive builds a .twa: each file as uint32 record length, a
// length-prefixed name, uint32 size, then the bytes; all zlib-compressed.
func archive(t *testing.T, files ...[2]string) []byte {
	t.Helper()
	var raw bytes.Buffer
	for _, f := range files {
		name, data := f[0], f[1]
		binary.Write(&raw, binary.LittleEndian, uint32(len(name)+1))
		raw.WriteByte(byte(len(name)))
		raw.WriteString(name)
		binary.Write(&raw, binary.LittleEndian, uint32(len(data)))
		raw.WriteString(data)
	}
	var z bytes.Buffer
	zw := zlib.NewWriter(&z)
	zw.Write(raw.Bytes())
	zw.Close()
	return z.Bytes()
}

func goldShip(name string) string {
	rec := make([]byte, shipRecord)
	rec[10] = byte(len(name))
	copy(rec[11:], name)
	return string(rec)
}

func TestReadAndMap(t *testing.T) {
	ships := goldShip("{N+}*** Pod ***{-g}") + goldShip("{N+r}P-51 {w}Mustang{-g}") +
		goldShip("Alien Derelict 1")
	data := archive(t,
		[2]string{`[GAMEDIR]\TWSECT.DAT`, strings.Repeat("x", 5000)},
		[2]string{`[GAMEDIR]\GAMESTAT.LST`, gameStat},
		[2]string{`[GAMEDIR]\GOLD\SHIPD.DAT`, ships},
		[2]string{`[GAMEDIR]\GOLD\PLAND.DAT`, "planets"},
	)
	a, err := ReadArchive(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, st := range a.Ships {
		names = append(names, st.Name)
	}
	if want := []string{"*** Pod ***", "P-51 Mustang", "Alien Derelict 1"}; !slices.Equal(names, want) {
		t.Errorf("ships = %q", names)
	}
	r := Map(a, nil)
	want := settings.Values{"turns_per_day": 9999, "initial_fighters": 99, "initial_credits": 32767,
		"initial_holds": 30, "inactive_days": 255, "max_planets_sector": 5, "max_corp_members": 15,
		"fedspace_ship_limit": 151, "photon_duration": 2, "show_stardock": 1, "lock_aliases": 1,
		// No TWGS counterpart, or deliberately left alone: BIGBANG's values.
		"colonist_regen": 750, "ferrengi_regen": 20}
	for k, n := range want {
		if r.Settings[k] != n {
			t.Errorf("%s = %d, want %d", k, r.Settings[k], n)
		}
	}
	if err := r.Settings.Validate(); err != nil {
		t.Error(err)
	}
	exact, approx, dropped := r.Counts()
	// Version is metadata; turns, credits and FedSpace are approximate;
	// time online, colonists, the torpedo price and sectors are dropped.
	if exact != 8 || approx != 3 || dropped != 4 {
		t.Errorf("counts = %d exact, %d approx, %d dropped", exact, approx, dropped)
	}
	// Record 1 is the Merchant Cruiser's: the edit renamed it.
	if len(r.Renames) != 2 || r.Renames[0] != "*** Pod ***" || r.Renames[1] != "P-51 Mustang" {
		t.Errorf("renames = %v", r.Renames)
	}
	sum := strings.Join(r.DroppedSummary(), "\n")
	for _, s := range []string{"12,000 sectors", "turns per warp", "planet types", "Hardware prices (1)"} {
		if !strings.Contains(sum, s) {
			t.Errorf("dropped summary lacks %q:\n%s", s, sum)
		}
	}
	// The made-up records have no holds or odds: raised to 1.03d's least.
	if notes := r.Notes(); len(notes) != 10 || !strings.Contains(notes[0], "unlimited became 9,999") ||
		notes[4] != "*** Pod *** maximum holds: 0 became 1, the least 1.03d allows" {
		t.Errorf("notes = %q", notes)
	}
}

// TWGS edits rename 1.03d's classes in place; unused records and stock
// names are left out, and names that don't fit are shortened and noted.
func TestRenames(t *testing.T) {
	names := make([]string, 20)
	names[0] = "*** Parachute ***"
	names[1] = "  AT-6   Texan "
	names[2] = "Scout Marauder"
	names[3] = "n/a"
	names[4] = "F/A-18E/F Super Hornet"
	names[5] = "o))LAND SPEEDER((o"
	names[17] = "Dreadnought" // past the 16 classes
	got, notes := renames(names, map[string]string{"F/A-18E/F Super Hornet": "Super Hornet"})
	want := ships.Renames{0: "*** Parachute ***", 1: "AT-6 Texan", 4: "Super Hornet", 5: "o]]LAND SPEEDER[[o"}
	if !maps.Equal(got, want) {
		t.Errorf("renames = %v, want %v", got, want)
	}
	if len(notes) != 2 || !strings.Contains(notes[0], `became "Super Hornet"`) ||
		!strings.Contains(notes[1], `became "o]]LAND SPEEDER[[o"`) {
		t.Errorf("notes = %q", notes)
	}
	if err := got.Check(); err != nil {
		t.Error(err)
	}
}

// Later TWGS releases write 382-byte ship records.
func TestShipNamesLateRecords(t *testing.T) {
	var b []byte
	for _, n := range []string{"*** Pod ***", "Trade Master"} {
		rec := make([]byte, shipRecordLate)
		rec[10] = byte(len(n))
		copy(rec[11:], n)
		b = append(b, rec...)
	}
	got := shipTypes(b)
	if len(got) != 2 || got[0].Name != "*** Pod ***" || got[1].Name != "Trade Master" {
		t.Errorf("ships = %+v", got)
	}
}

func TestReadArchiveRejects(t *testing.T) {
	for name, data := range map[string][]byte{
		"not zlib":    []byte("hello"),
		"no gamestat": archive(t, [2]string{`[GAMEDIR]\TWUSER.DAT`, "x"}),
		"huge name": func() []byte {
			var z bytes.Buffer
			zw := zlib.NewWriter(&z)
			binary.Write(zw, binary.LittleEndian, uint32(1<<20))
			zw.Close()
			return z.Bytes()
		}(),
		"truncated": archive(t, [2]string{`[GAMEDIR]\GAMESTAT.LST`, gameStat})[:20],
	} {
		if _, err := ReadArchive(bytes.NewReader(data)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// The shipped presets must fill the form with values it accepts.
func TestShippedPresets(t *testing.T) {
	ps := Edits()
	if len(ps) == 0 {
		t.Fatal("no presets")
	}
	seen := map[string]bool{}
	for _, p := range ps {
		if seen[p.Key] || p.Key == "" {
			t.Errorf("duplicate or empty key %q", p.Key)
		}
		seen[p.Key] = true
		if p.Name == "" || p.Author == "" || p.Blurb == "" || p.Topic == 0 || p.Year == 0 {
			t.Errorf("%s: missing attribution", p.Key)
		}
		if !strings.HasPrefix(p.URL(), "https://classictw.com/viewtopic.php?t=") {
			t.Errorf("%s: url %s", p.Key, p.URL())
		}
		for _, f := range settings.Fields {
			if _, ok := p.Settings[f.Key]; !ok {
				t.Errorf("%s: no %s", p.Key, f.Key)
			}
		}
		if err := p.Settings.Validate(); err != nil {
			t.Errorf("%s: %v", p.Key, err)
		}
		if len(p.Dropped) == 0 {
			t.Errorf("%s: says nothing was dropped", p.Key)
		}
		if err := p.ShipNames.Check(); err != nil {
			t.Errorf("%s: %v", p.Key, err)
		}
		// Funsville left TW3's ships alone, so it has none.
		if p.ShipStats == nil && p.Key != "funsville" {
			t.Errorf("%s: no ship stats", p.Key)
		} else if p.ShipStats != nil {
			for c, cs := range p.ShipStats {
				if err := cs.Check(); err != nil {
					t.Errorf("%s class %d: %v", p.Key, c, err)
				}
			}
		}
		if got, ok := Lookup(p.Key); !ok || got.Name != p.Name {
			t.Errorf("lookup %s", p.Key)
		}
	}
	if _, ok := Lookup("nope"); ok {
		t.Error("found a preset that doesn't exist")
	}
}

func TestNumber(t *testing.T) {
	for in, want := range map[string]int{"1,200 Turns": 1200, "5,000 cr": 5000, "3%": 3, "$100": 100, "2 Sec": 2} {
		if n, ok := number(in); !ok || n != want {
			t.Errorf("number(%q) = %d %v", in, n, ok)
		}
	}
	if _, ok := number("N/A"); ok {
		t.Error("N/A parsed")
	}
}

// Without a hand-picked name, long names lose padding, small words and
// decorations before whole words.
func TestFitName(t *testing.T) {
	for in, want := range map[string]string{
		"-=[ SPACEBALL 1 ]=-":                "-=[SPACEBALL 1]=-",
		"-=- Black Widow -=-":                "-=-Black Widow-=-",
		"WinneBago With Wings":               "WinneBago w/ Wings",
		"Pizza The Hut's Limo":               "Pizza Hut's Limo",
		"Fokker Dr.1 Triplane":               "Fokker Dr.1",
		"=(@.@)= Black Cat ?":                "=[@.@]=Black Cat?",
		"Supercalifragilisticexpialidocious": "Supercalifragilist",
	} {
		if got, ok := fitName(in, nil); !ok || got != want {
			t.Errorf("fitName(%q) = %q, want %q", in, got, want)
		}
	}
}

// The house presets are complete, valid settings, and don't clash with
// the edits.
func TestHousePresets(t *testing.T) {
	for _, p := range HouseList() {
		if !p.House() || p.Name == "" || p.Blurb == "" {
			t.Errorf("%s: incomplete", p.Key)
		}
		for _, f := range settings.Fields {
			if _, ok := p.Settings[f.Key]; !ok {
				t.Errorf("%s: no %s", p.Key, f.Key)
			}
		}
		if err := p.Settings.Validate(); err != nil {
			t.Errorf("%s: %v", p.Key, err)
		}
		for _, e := range Edits() {
			if e.Key == p.Key {
				t.Errorf("%s: also an edit's key", p.Key)
			}
		}
		if got, ok := Lookup(p.Key); !ok || got.Name != p.Name {
			t.Errorf("lookup %s", p.Key)
		}
	}
	for _, e := range List() {
		if !slices.Contains(offered, e.Key) {
			t.Errorf("%s offered", e.Key)
		}
	}
	if len(List()) != len(offered) {
		t.Errorf("offered %d edits, want %d", len(List()), len(offered))
	}
	if p, ok := Lookup(Default); !ok || p.Key != HouseList()[0].Key {
		t.Errorf("default %q isn't the first house preset", Default)
	}
	// Games made from a retired preset or an edit no longer offered
	// still find it.
	for _, k := range []string{"ice2010", "hht2021", "funsville", "greekgods2", "ww1"} {
		if _, ok := Lookup(k); !ok {
			t.Errorf("lookup %s", k)
		}
	}
	fast, _ := Lookup("fast")
	if fast.Settings["turns_per_day"] != 1000 || fast.Settings["photon_duration"] != 20 || fast.Rivals != 5 {
		t.Errorf("fast = %+v", fast)
	}
}
