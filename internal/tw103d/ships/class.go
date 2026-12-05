package ships

import (
	_ "embed"
	"fmt"

	"github.com/mrdon/twvault/internal/tw103d/twdata"
)

// stock.dat is SHIPSTAT.DAT as 1.03d writes it after BIGBANG and EXTERN.
//
//go:embed stock.dat
var stockDat []byte

// Stock returns the classes as a fresh 1.03d game has them.
func Stock() [Classes]Stats {
	all, err := DecodeStats(stockDat)
	if err != nil {
		panic(err)
	}
	return all
}

// MaxStat is the most any number in SHIPSTAT.DAT holds.
const MaxStat = twdata.MaxStat

// ClassStats is a class's stats as a sysop edits them: every field of
// Stats except turns per warp, a Pascal real whose effect on play hasn't
// been pinned down, so it stays as the game set it. It's plain data, for
// storing an edit and filling a form.
type ClassStats struct {
	HoldCost     int  `json:"hold_cost"`
	DriveCost    int  `json:"drive_cost"`
	ComputerCost int  `json:"computer_cost"`
	HullCost     int  `json:"hull_cost"`
	MaxHolds     int  `json:"max_holds"`
	InitHolds    int  `json:"init_holds"`
	MaxFighters  int  `json:"max_fighters"`
	MaxShields   int  `json:"max_shields"`
	OffenseOdds  int  `json:"offense_odds"` // times 10
	MaxAttack    int  `json:"max_attack"`
	MaxMines     int  `json:"max_mines"`
	MaxBeacons   int  `json:"max_beacons"`
	MaxGenesis   int  `json:"max_genesis"`
	MaxPhotons   int  `json:"max_photons"`
	LongRange    bool `json:"long_range,omitempty"`
	TransWarp    bool `json:"transwarp,omitempty"`
	PlanetScan   bool `json:"planet_scan,omitempty"`
}

// Price is the class's shipyard price, its four costs added up.
func (c ClassStats) Price() int { return c.HoldCost + c.DriveCost + c.ComputerCost + c.HullCost }

// Class returns s's editable stats.
func (s Stats) Class() ClassStats {
	return ClassStats{s.HoldCost, s.DriveCost, s.ComputerCost, s.HullCost, s.MaxHolds, s.InitHolds,
		s.MaxFighters, s.MaxShields, s.OffenseOdds, s.MaxAttack, s.MaxMines, s.MaxBeacons, s.MaxGenesis,
		s.MaxPhotons, s.LongRange, s.TransWarp, s.PlanetScan}
}

// SetClass sets s's editable stats to c, leaving the rest as they are.
func (s *Stats) SetClass(c ClassStats) {
	s.HoldCost, s.DriveCost, s.ComputerCost, s.HullCost = c.HoldCost, c.DriveCost, c.ComputerCost, c.HullCost
	s.MaxHolds, s.InitHolds, s.MaxFighters, s.MaxShields = c.MaxHolds, c.InitHolds, c.MaxFighters, c.MaxShields
	s.OffenseOdds, s.MaxAttack, s.MaxMines, s.MaxBeacons = c.OffenseOdds, c.MaxAttack, c.MaxMines, c.MaxBeacons
	s.MaxGenesis, s.MaxPhotons = c.MaxGenesis, c.MaxPhotons
	s.LongRange, s.TransWarp, s.PlanetScan = c.LongRange, c.TransWarp, c.PlanetScan
}

// StockClasses returns every class's editable stats in a fresh game.
func StockClasses() [Classes]ClassStats {
	var out [Classes]ClassStats
	for i, s := range Stock() {
		out[i] = s.Class()
	}
	return out
}

// StatField is one editable stat, for forms and messages.
type StatField struct {
	Key    string // the JSON and form key
	Name   string
	Bool   bool // a fitment, set or not
	Tenths bool // stored times 10, shown with one decimal (odds)
	Min    int
	Int    func(*ClassStats) *int
	Flag   func(*ClassStats) *bool
}

// StatFields lists the editable stats in catalog order.
var StatFields = []StatField{
	{Key: "hold_cost", Name: "hold cost", Int: func(c *ClassStats) *int { return &c.HoldCost }},
	{Key: "drive_cost", Name: "drive cost", Int: func(c *ClassStats) *int { return &c.DriveCost }},
	{Key: "computer_cost", Name: "computer cost", Int: func(c *ClassStats) *int { return &c.ComputerCost }},
	{Key: "hull_cost", Name: "hull cost", Int: func(c *ClassStats) *int { return &c.HullCost }},
	{Key: "max_holds", Name: "maximum holds", Min: 1, Int: func(c *ClassStats) *int { return &c.MaxHolds }},
	{Key: "init_holds", Name: "starting holds", Min: 1, Int: func(c *ClassStats) *int { return &c.InitHolds }},
	{Key: "max_fighters", Name: "maximum fighters", Int: func(c *ClassStats) *int { return &c.MaxFighters }},
	{Key: "max_shields", Name: "maximum shields", Int: func(c *ClassStats) *int { return &c.MaxShields }},
	// Odds of 0 would make the class unable to win any fight.
	{Key: "offense_odds", Name: "offensive odds", Tenths: true, Min: 1, Int: func(c *ClassStats) *int { return &c.OffenseOdds }},
	{Key: "max_attack", Name: "fighters per attack", Int: func(c *ClassStats) *int { return &c.MaxAttack }},
	{Key: "max_mines", Name: "maximum mines", Int: func(c *ClassStats) *int { return &c.MaxMines }},
	{Key: "max_beacons", Name: "maximum beacons", Int: func(c *ClassStats) *int { return &c.MaxBeacons }},
	{Key: "max_genesis", Name: "maximum genesis torpedoes", Int: func(c *ClassStats) *int { return &c.MaxGenesis }},
	{Key: "max_photons", Name: "maximum photon missiles", Int: func(c *ClassStats) *int { return &c.MaxPhotons }},
	{Key: "long_range", Name: "long range scanner", Bool: true, Flag: func(c *ClassStats) *bool { return &c.LongRange }},
	{Key: "transwarp", Name: "TransWarp drive", Bool: true, Flag: func(c *ClassStats) *bool { return &c.TransWarp }},
	{Key: "planet_scan", Name: "planet scanner", Bool: true, Flag: func(c *ClassStats) *bool { return &c.PlanetScan }},
}

// Check reports the first stat 1.03d can't store or play with.
func (c ClassStats) Check() error {
	for _, f := range StatFields {
		if f.Bool {
			continue
		}
		if n := *f.Int(&c); n < f.Min || n > MaxStat {
			return fmt.Errorf("%s must be %d to %d", f.Name, f.Min, MaxStat)
		}
	}
	if c.InitHolds > c.MaxHolds {
		return fmt.Errorf("starting holds can't be more than maximum holds")
	}
	return nil
}
