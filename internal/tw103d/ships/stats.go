// Package ships reads and edits the ship classes of a TradeWars 2002
// v1.03d game: their stats, kept in the data file SHIPSTAT.DAT, and their
// names, which are built into the programs.
//
// Stats are game data. 1.03d reads them from SHIPSTAT.DAT each session,
// so a sysop's edit there changes the game without touching a program,
// the same way TEDIT's settings do: the 1993 "TWFiles Version Two"
// layout names the fields, and editing them changed what the game showed
// (see TestShipEditsReachTheGame in internal/game, and
// docs/tw103d-edits.md).
//
// Names are not game data. They are a table of Pascal strings in the
// data segment of TW2002.EXE, TEDIT.EXE and EXTERN.EXE, so renaming a
// class means patching copies of those programs (see names.go). That is
// opt-in and never the default.
package ships

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
)

// StatsFile is the data file holding the ship classes' stats.
const StatsFile = "SHIPSTAT.DAT"

// Classes is how many ship classes 1.03d has: the Escape Pod (0) and
// fifteen ships.
const Classes = 16

const statsRecord = 45

// StatsSize is SHIPSTAT.DAT's size: a record per class.
const StatsSize = Classes * statsRecord

// Stats is one class's record in SHIPSTAT.DAT. Integers are
// little-endian 16-bit, as Turbo Pascal stored them.
type Stats struct {
	HoldCost     int // offset 0: credits per hold, in the shipyard's price
	DriveCost    int // 2
	ComputerCost int // 4
	HullCost     int // 6
	MaxHolds     int // 8
	InitHolds    int // 10: holds a newly bought ship comes with
	// TurnsPerWarp is the 6-byte Turbo Pascal real at 12, kept as stored:
	// it scales how many moves a day the ship's owner gets.
	TurnsPerWarp [6]byte
	MaxFighters  int  // 18
	MaxShields   int  // 20
	OffenseOdds  int  // 22: combat odds times 10
	MaxMines     int  // 24
	MaxBeacons   int  // 26
	MaxGenesis   int  // 28
	LongRange    bool // 30: can carry a holographic scanner
	TransWarp    bool // 31
	PlanetScan   bool // 32
	MaxPhotons   int  // 37
	MaxAttack    int  // 39: fighters per attack wave

	raw [statsRecord]byte // the bytes TWFiles doesn't name, kept as read
}

// Price is the ship's base cost in the shipyard: its four costs added up,
// as the game's ship catalog shows it.
func (s Stats) Price() int { return s.HoldCost + s.DriveCost + s.ComputerCost + s.HullCost }

type intField struct {
	off int
	get func(*Stats) *int
}

var intFields = []intField{
	{0, func(s *Stats) *int { return &s.HoldCost }},
	{2, func(s *Stats) *int { return &s.DriveCost }},
	{4, func(s *Stats) *int { return &s.ComputerCost }},
	{6, func(s *Stats) *int { return &s.HullCost }},
	{8, func(s *Stats) *int { return &s.MaxHolds }},
	{10, func(s *Stats) *int { return &s.InitHolds }},
	{18, func(s *Stats) *int { return &s.MaxFighters }},
	{20, func(s *Stats) *int { return &s.MaxShields }},
	{22, func(s *Stats) *int { return &s.OffenseOdds }},
	{24, func(s *Stats) *int { return &s.MaxMines }},
	{26, func(s *Stats) *int { return &s.MaxBeacons }},
	{28, func(s *Stats) *int { return &s.MaxGenesis }},
	{37, func(s *Stats) *int { return &s.MaxPhotons }},
	{39, func(s *Stats) *int { return &s.MaxAttack }},
}

// DecodeStats reads every class from SHIPSTAT.DAT's bytes.
func DecodeStats(b []byte) ([Classes]Stats, error) {
	var out [Classes]Stats
	if len(b) < Classes*statsRecord {
		return out, fmt.Errorf("%s is %d bytes, want %d", StatsFile, len(b), Classes*statsRecord)
	}
	for i := range out {
		s := &out[i]
		copy(s.raw[:], b[i*statsRecord:])
		for _, f := range intFields {
			*f.get(s) = int(int16(binary.LittleEndian.Uint16(s.raw[f.off:])))
		}
		copy(s.TurnsPerWarp[:], s.raw[12:18])
		s.LongRange, s.TransWarp, s.PlanetScan = s.raw[30] != 0, s.raw[31] != 0, s.raw[32] != 0
	}
	return out, nil
}

// EncodeStats writes the classes back, leaving unnamed bytes as read.
func EncodeStats(all [Classes]Stats) ([]byte, error) {
	out := make([]byte, 0, Classes*statsRecord)
	for i := range all {
		s := all[i]
		rec := s.raw
		for _, f := range intFields {
			n := *f.get(&s)
			if n < 0 || n > 32767 {
				return nil, fmt.Errorf("ship class %d: %d is out of range 0-32767 at offset %d", i, n, f.off)
			}
			binary.LittleEndian.PutUint16(rec[f.off:], uint16(n))
		}
		copy(rec[12:18], s.TurnsPerWarp[:])
		rec[30], rec[31], rec[32] = flag(s.LongRange), flag(s.TransWarp), flag(s.PlanetScan)
		out = append(out, rec[:]...)
	}
	return out, nil
}

func flag(b bool) byte {
	if b {
		return 1
	}
	return 0
}

// ReadStats reads the classes of the game in gameDir.
func ReadStats(gameDir string) ([Classes]Stats, error) {
	b, err := os.ReadFile(filepath.Join(gameDir, StatsFile))
	if err != nil {
		return [Classes]Stats{}, err
	}
	return DecodeStats(b)
}

// WriteStats replaces the classes of the game in gameDir. Run it only
// while no game program has the files open.
func WriteStats(gameDir string, all [Classes]Stats) error {
	b, err := EncodeStats(all)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(gameDir, StatsFile), b, 0o644)
}

// ScalePrices sets every class's four costs to percent of what they are,
// rounding to the nearest credit. Cheaper ships are a short game's lever:
// upgrades come within a few days' trading instead of weeks.
func ScalePrices(all *[Classes]Stats, percent int) error {
	if percent < 10 || percent > 100 {
		return fmt.Errorf("ship prices must be 10 to 100 percent, not %d", percent)
	}
	for i := range all {
		s := &all[i]
		for _, c := range []*int{&s.HoldCost, &s.DriveCost, &s.ComputerCost, &s.HullCost} {
			*c = (*c*percent + 50) / 100
		}
	}
	return nil
}
