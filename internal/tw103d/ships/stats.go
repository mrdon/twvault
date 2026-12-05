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
	"fmt"
	"os"
	"path/filepath"

	"github.com/mrdon/twvault/internal/tw103d/twdata"
)

// StatsFile is the data file holding the ship classes' stats.
const StatsFile = twdata.StatsFile

// Classes is how many ship classes 1.03d has: the Escape Pod (0) and
// fifteen ships.
const Classes = twdata.Classes

// StatsSize is SHIPSTAT.DAT's size: a record per class.
const StatsSize = twdata.StatsSize

// Stats is one class's record in SHIPSTAT.DAT (twdata.ShipClass, which
// says where each field is), plus the bytes it was read from.
type Stats struct {
	HoldCost     int // credits per hold, in the shipyard's price
	DriveCost    int
	ComputerCost int
	HullCost     int
	MaxHolds     int
	InitHolds    int // holds a newly bought ship comes with
	// TurnsPerWarp is a Pascal real, kept as stored: it scales how many
	// moves a day the ship's owner gets.
	TurnsPerWarp [6]byte
	MaxFighters  int
	MaxShields   int
	OffenseOdds  int // combat odds times 10
	MaxMines     int
	MaxBeacons   int
	MaxGenesis   int
	LongRange    bool // can carry a holographic scanner
	TransWarp    bool
	PlanetScan   bool
	MaxPhotons   int
	MaxAttack    int // fighters per attack wave

	raw [twdata.ShipClassSize]byte // the record as read: its unnamed bytes are kept
}

// Price is the ship's base cost in the shipyard: its four costs added up,
// as the game's ship catalog shows it.
func (s Stats) Price() int { return s.HoldCost + s.DriveCost + s.ComputerCost + s.HullCost }

func fromRecord(c twdata.ShipClass, b []byte) Stats {
	s := Stats{c.HoldCost, c.DriveCost, c.ComputerCost, c.HullCost, c.MaxHolds, c.InitHolds, c.TurnsPerWarp,
		c.MaxFighters, c.MaxShields, c.OffenseOdds, c.MaxMines, c.MaxBeacons, c.MaxGenesis, c.LongRange,
		c.TransWarp, c.PlanetScan, c.MaxPhotons, c.MaxAttack, [twdata.ShipClassSize]byte{}}
	copy(s.raw[:], b)
	return s
}

// record is s as a SHIPSTAT.DAT record over the bytes it was read from.
func (s Stats) record() twdata.ShipClass {
	c := twdata.DecodeShipClass(s.raw[:])
	c.HoldCost, c.DriveCost, c.ComputerCost, c.HullCost = s.HoldCost, s.DriveCost, s.ComputerCost, s.HullCost
	c.MaxHolds, c.InitHolds, c.TurnsPerWarp = s.MaxHolds, s.InitHolds, s.TurnsPerWarp
	c.MaxFighters, c.MaxShields, c.OffenseOdds = s.MaxFighters, s.MaxShields, s.OffenseOdds
	c.MaxMines, c.MaxBeacons, c.MaxGenesis = s.MaxMines, s.MaxBeacons, s.MaxGenesis
	c.LongRange, c.TransWarp, c.PlanetScan = s.LongRange, s.TransWarp, s.PlanetScan
	c.MaxPhotons, c.MaxAttack = s.MaxPhotons, s.MaxAttack
	return c
}

// DecodeStats reads every class from SHIPSTAT.DAT's bytes.
func DecodeStats(b []byte) ([Classes]Stats, error) {
	var out [Classes]Stats
	all, err := twdata.DecodeStats(b)
	if err != nil {
		return out, err
	}
	for i, c := range all {
		out[i] = fromRecord(c, twdata.ShipClasses.Bytes(b, i))
	}
	return out, nil
}

// EncodeStats writes the classes back, leaving unnamed bytes as read.
func EncodeStats(all [Classes]Stats) ([]byte, error) {
	var recs [Classes]twdata.ShipClass
	for i, s := range all {
		recs[i] = s.record()
	}
	return twdata.EncodeStats(recs)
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
