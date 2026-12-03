// Package settings reads and writes the game-wide settings of a
// TradeWars 2002 v1.03d game: the ones a sysop changes with TEDIT, kept
// in the general record at the start of TWDATA.DAT.
//
// TEDIT is an interactive full-screen program, so tools that set up a
// game unattended write the record directly instead. Only fields whose
// offsets were checked against TEDIT are listed (see Fields): the 1993
// "TWFiles Version Two" layout was the lead, but it is wrong elsewhere,
// so nothing here relies on it alone. testdata holds the general records
// the checks used.
package settings

import (
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// DataFile is the game data file holding the general record.
const DataFile = "TWDATA.DAT"

// recordSize is the part of TWDATA.DAT read and written here: the
// general record (players start at byte 252, per TWFiles).
const recordSize = 248

// Field is one setting in the general record. All are little-endian
// 16-bit integers, as Turbo Pascal stored them.
type Field struct {
	Key  string // stable name, e.g. "turns_per_day"
	Name string // plain words for a form
	Help string // a short explanation, "" if the name says it all
	// Offset is the byte offset in TWDATA.DAT.
	Offset   int
	Min, Max int
	// Bool fields are yes/no: 0 or 1.
	Bool bool
	// ZeroMeans, if non-zero, is the value TEDIT shows (and writes when
	// it saves) for a stored 0: BIGBANG leaves some fields at 0.
	ZeroMeans int
}

// How each offset was checked, against TWDATA.DAT from a fresh BIGBANG
// -LOCL in the emulator:
//
//   - TEDIT's "General information, screen one" (unregistered copies
//     may edit it) was used to change each value, and TWDATA.DAT diffed:
//     testdata/bigbang.gen became testdata/tedit-screen1.gen.
//   - Screen two can't be edited by an unregistered TEDIT, so values
//     were written at the offsets instead and TEDIT's screen two showed
//     them (testdata/screen2-patched.gen: Ferrengi 1 in 12, aliens 1 in
//     17, aliases locked out, StarDock shown). TEDIT's save from screen
//     one also wrote its defaults (30, 30) at the two move-odds offsets.
//   - The corp, planet, colonist, FedSpace and photon fields were found
//     the same way: distinct values written at candidate offsets, and
//     TEDIT's screens one and two showed each where expected
//     (testdata/more-patched.gen: 7 traders per corp, 9 planets per
//     sector, 751 colonists a day, FedSpace limit 17, photon wave 13
//     seconds; 803 at 242 was the daily log limit, and 11, 19 and 23 at
//     106, 114 and 116 showed nowhere). The game's own status screen (V)
//     then showed the same values to a player.
var Fields = []Field{
	{Key: "turns_per_day", Name: "Turns per day", Offset: 214, Min: 1, Max: 9999,
		Help: "Base moves each trader gets a day (ships multiply it)."},
	{Key: "initial_credits", Name: "Starting credits", Offset: 224, Min: 0, Max: 32767},
	{Key: "initial_fighters", Name: "Starting fighters", Offset: 222, Min: 0, Max: 2500},
	{Key: "initial_holds", Name: "Starting cargo holds", Offset: 226, Min: 1, Max: 75},
	{Key: "inactive_days", Name: "Days before an idle trader is deleted", Offset: 228, Min: 1, Max: 999},
	{Key: "ferrengi_regen", Name: "Ferrengi regeneration (percent)", Offset: 232, Min: 0, Max: 100,
		Help: "How much of their strength the Ferrengi win back each night."},
	{Key: "ferrengi_move", Name: "Ferrengi move odds (1 in N)", Offset: 96, Min: 1, Max: 1000, ZeroMeans: 30,
		Help: "Each time a trader moves, a Ferrengi moves with a chance of 1 in N. Smaller is busier."},
	{Key: "alien_move", Name: "Alien move odds (1 in N)", Offset: 98, Min: 1, Max: 1000, ZeroMeans: 30},
	{Key: "lock_aliases", Name: "Make traders use their real names", Offset: 104, Bool: true, Max: 1,
		Help: "TEDIT's \"Lock out aliases\"."},
	{Key: "show_stardock", Name: "Show where the StarDock is", Offset: 110, Bool: true, Max: 1,
		Help: "Lists the StarDock's sector in the game status."},
	{Key: "max_corp_members", Name: "Traders allowed on a corp", Offset: 218, Min: 0, Max: 150,
		Help: "0 means no limit."},
	{Key: "max_planets_sector", Name: "Planets allowed in one sector", Offset: 236, Min: 1, Max: 150},
	{Key: "colonist_regen", Name: "Colonists born on Terra each day", Offset: 240, Min: 0, Max: 32767},
	{Key: "fedspace_ship_limit", Name: "Ships that may stay in FedSpace overnight", Offset: 112, Min: 0, Max: 151,
		Help: "0 evicts everyone; 151 turns the limit off."},
	{Key: "photon_duration", Name: "Photon wave length (seconds)", Offset: 108, Min: 0, Max: 60,
		Help: "0 turns Photon Missiles off."},
}

// Values maps Field.Key to a value (0 or 1 for Bool fields).
type Values map[string]int

// Field returns the field with the given key.
func Lookup(key string) (Field, bool) {
	for _, f := range Fields {
		if f.Key == key {
			return f, true
		}
	}
	return Field{}, false
}

// Defaults are the values a fresh BIGBANG gives a game, as TEDIT shows
// them.
func Defaults() Values {
	return Values{
		"turns_per_day": 60, "initial_credits": 300, "initial_fighters": 30,
		"initial_holds": 20, "inactive_days": 21, "ferrengi_regen": 20,
		"ferrengi_move": 30, "alien_move": 30, "lock_aliases": 0, "show_stardock": 0,
		"max_corp_members": 5, "max_planets_sector": 5, "colonist_regen": 750,
		"fedspace_ship_limit": 0, "photon_duration": 0,
	}
}

// Validate checks every value is a known field within its range.
func (v Values) Validate() error {
	for k, n := range v {
		f, ok := Lookup(k)
		if !ok {
			return fmt.Errorf("unknown setting %q", k)
		}
		if n < f.Min || n > f.Max {
			return fmt.Errorf("%s must be from %d to %d", f.Name, f.Min, f.Max)
		}
	}
	return nil
}

// Read returns every field's value from the game in gameDir.
func Read(gameDir string) (Values, error) {
	f, err := os.Open(filepath.Join(gameDir, DataFile))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	rec := make([]byte, recordSize)
	if _, err := io.ReadFull(f, rec); err != nil {
		return nil, fmt.Errorf("%s: %w", DataFile, err)
	}
	return Decode(rec), nil
}

// Decode reads the fields from a general record (at least 248 bytes).
func Decode(rec []byte) Values {
	out := Values{}
	for _, f := range Fields {
		n := int(int16(binary.LittleEndian.Uint16(rec[f.Offset:])))
		if n == 0 && f.ZeroMeans != 0 {
			n = f.ZeroMeans
		}
		out[f.Key] = n
	}
	return out
}

// Encode writes the given values into a general record in place; fields
// not in v are left alone.
func Encode(rec []byte, v Values) error {
	if err := v.Validate(); err != nil {
		return err
	}
	if len(rec) < recordSize {
		return fmt.Errorf("general record is %d bytes, want %d", len(rec), recordSize)
	}
	for _, f := range Fields {
		if n, ok := v[f.Key]; ok {
			binary.LittleEndian.PutUint16(rec[f.Offset:], uint16(int16(n)))
		}
	}
	return nil
}

// Write sets the given values in the game in gameDir. Run it only while
// no game program has the files open.
func Write(gameDir string, v Values) error {
	f, err := os.OpenFile(filepath.Join(gameDir, DataFile), os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	rec := make([]byte, recordSize)
	if _, err := io.ReadFull(f, rec); err != nil {
		return fmt.Errorf("%s: %w", DataFile, err)
	}
	if err := Encode(rec, v); err != nil {
		return err
	}
	if _, err := f.WriteAt(rec, 0); err != nil {
		return err
	}
	return f.Close()
}
