package twdata

import "fmt"

// ShipClasses are SHIPSTAT.DAT's records: one a ship class, the Escape
// Pod (0) and fifteen ships. 1.03d reads them each session, so a
// sysop's edit changes the game without touching a program. The 1993
// "TWFiles Version Two" layout names the fields, and editing them
// changed what the game showed (TestShipEditsReachTheGame in
// internal/game, and docs/tw103d-edits.md).
var ShipClasses = Kind[ShipClass]{Table{File: StatsFile, Size: ShipClassSize, Last: Classes - 1},
	DecodeShipClass, ShipClass.Encode}

// Classes is how many ship classes 1.03d has.
const Classes = 16

// ShipClassSize is a ship class record's size.
const ShipClassSize = 45

// StatsSize is SHIPSTAT.DAT's size: a record a class.
const StatsSize = Classes * ShipClassSize

// MaxStat is the most any number in SHIPSTAT.DAT holds (a Pascal
// integer).
const MaxStat = 32767

// ShipClass is a ship class's record in SHIPSTAT.DAT.
type ShipClass struct {
	HoldCost     int // offset 0: credits per hold, in the shipyard's price
	DriveCost    int // 2
	ComputerCost int // 4
	HullCost     int // 6
	MaxHolds     int // 8
	InitHolds    int // 10: holds a newly bought ship comes with
	// TurnsPerWarp is the Real48 at 12, kept as stored: despite the
	// TWFiles name, it is the ship's share of the base day (DayShare).
	TurnsPerWarp [Real48Size]byte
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

	raw [ShipClassSize]byte
}

const (
	classTurnsPerWarp = 12
	classLongRange    = 30
	classTransWarp    = 31
	classPlanetScan   = 32
)

var classInts = []struct {
	off int
	get func(*ShipClass) *int
}{
	{0, func(s *ShipClass) *int { return &s.HoldCost }},
	{2, func(s *ShipClass) *int { return &s.DriveCost }},
	{4, func(s *ShipClass) *int { return &s.ComputerCost }},
	{6, func(s *ShipClass) *int { return &s.HullCost }},
	{8, func(s *ShipClass) *int { return &s.MaxHolds }},
	{10, func(s *ShipClass) *int { return &s.InitHolds }},
	{18, func(s *ShipClass) *int { return &s.MaxFighters }},
	{20, func(s *ShipClass) *int { return &s.MaxShields }},
	{22, func(s *ShipClass) *int { return &s.OffenseOdds }},
	{24, func(s *ShipClass) *int { return &s.MaxMines }},
	{26, func(s *ShipClass) *int { return &s.MaxBeacons }},
	{28, func(s *ShipClass) *int { return &s.MaxGenesis }},
	{37, func(s *ShipClass) *int { return &s.MaxPhotons }},
	{39, func(s *ShipClass) *int { return &s.MaxAttack }},
}

// DecodeShipClass decodes a ship class record.
func DecodeShipClass(b []byte) ShipClass {
	var s ShipClass
	copy(s.raw[:], b)
	for _, f := range classInts {
		*f.get(&s) = Int16(b, f.off)
	}
	copy(s.TurnsPerWarp[:], b[classTurnsPerWarp:])
	s.LongRange, s.TransWarp, s.PlanetScan = b[classLongRange] != 0, b[classTransWarp] != 0, b[classPlanetScan] != 0
	return s
}

// Encode is the record with s's fields written over the bytes it was
// decoded from. Numbers are 0 to MaxStat: the game has no use for a
// negative one.
func (s ShipClass) Encode() ([]byte, error) {
	b := s.raw[:]
	for _, f := range classInts {
		n := *f.get(&s)
		if n < 0 || n > MaxStat {
			return nil, fmt.Errorf("%d is out of range 0-%d at offset %d", n, MaxStat, f.off)
		}
		_ = putInt16(b, f.off, n)
	}
	copy(b[classTurnsPerWarp:], s.TurnsPerWarp[:])
	b[classLongRange], b[classTransWarp], b[classPlanetScan] = flag(s.LongRange), flag(s.TransWarp), flag(s.PlanetScan)
	return b, nil
}

func flag(b bool) byte {
	if b {
		return 1
	}
	return 0
}

// DayShare is the ship's share of the game's turns a day: a day's
// turns in it are DayShare * turns_per_day, rounded (a trade-in for a
// Colonial Transport at 60 a day leaves 35). Stock: Scout 2, Merchant
// Cruiser 1, Colonial Transport 0.583.
func (s ShipClass) DayShare() float64 { return Real48(s.TurnsPerWarp[:]) }

// Price is the class's base cost in the shipyard: its four costs added
// up, as the game's ship catalog shows it.
func (s ShipClass) Price() int { return s.HoldCost + s.DriveCost + s.ComputerCost + s.HullCost }

// DecodeStats decodes all of SHIPSTAT.DAT.
func DecodeStats(b []byte) ([Classes]ShipClass, error) {
	var out [Classes]ShipClass
	if len(b) < StatsSize {
		return out, fmt.Errorf("%s is %d bytes, want %d", StatsFile, len(b), StatsSize)
	}
	copy(out[:], ShipClasses.All(b))
	return out, nil
}

// EncodeStats encodes all of SHIPSTAT.DAT.
func EncodeStats(all [Classes]ShipClass) ([]byte, error) {
	out := make([]byte, 0, StatsSize)
	for i, s := range all {
		b, err := s.Encode()
		if err != nil {
			return nil, fmt.Errorf("ship class %d: %w", i, err)
		}
		out = append(out, b...)
	}
	return out, nil
}
