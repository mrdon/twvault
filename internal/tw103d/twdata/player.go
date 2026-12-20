package twdata

// RecordSize is the size of every record in TWDATA.DAT.
const RecordSize = 126

// Players are the player records: TWDATA.DAT's records 2 to 151 (player
// N at N*126), after the two game records. A player's record number is
// also their ship's (Ships), their bank account's (Bank) and the owner
// number of what they own (Owner).
var Players = Kind[Player]{Table{File: DataFile, Size: RecordSize, First: 2, Last: 151}, DecodePlayer, Player.Encode}

// Player record fields, as offsets into the record. Mapped by comparing
// records with the info (I) display while moving, trading and patching
// single fields; unlisted bytes are unknown.
const (
	PlayerName       = 0   // String[41]: the trader name (maybe an alias)
	PlayerBBSName    = 42  // String[41]: the BBS user name
	PlayerLastOn     = 84  // word: days since 1988-01-01 (see Game.Day)
	PlayerKilledBy   = 86  // word: who destroyed the ship; 0 until then
	PlayerTurns      = 88  // word
	PlayerShields    = 90  // word
	PlayerSector     = 92  // word (see Player.Sector)
	PlayerFighters   = 94  // word
	PlayerHolds      = 96  // word
	PlayerFuelOre    = 98  // word
	PlayerOrganics   = 100 // word
	PlayerEquipment  = 102 // word
	PlayerBlownUp    = 104 // word
	PlayerCorp       = 106 // word: 0 when on no corp
	PlayerColonists  = 108 // word
	PlayerActive     = 110 // word: 1, or 0 once deleted (idle)
	PlayerLastSector = 114 // word: the sector moved from
	PlayerAlignment  = 116 // int16
	PlayerExperience = 118 // word
	PlayerCredits    = 120 // Real48
)

// NameMax is the longest name a String[41] holds.
const NameMax = 41

// Player is a player record.
type Player struct {
	Name    string // the trader name, as stored (maybe an alias)
	BBSName string // the caller's name, as the BBS passed it
	// LastOn is the game day (Game.Day's count) the trader last
	// entered on. The login refills turns when it is before today; a
	// destroyed trader's is set to tomorrow, which locks them out.
	LastOn int
	// KilledBy is nonzero from the ship's destruction until the trader
	// restarts, the next day.
	KilledBy int
	Turns    int
	Shields  int
	// Sector is the word as stored. A ship left overnight in a citadel
	// is recorded at its planet's sector plus 1,000 (see InSector).
	Sector     int
	Fighters   int
	Holds      int
	FuelOre    int
	Organics   int
	Equipment  int
	BlownUp    int
	Corp       int
	Colonists  int
	LastSector int
	Alignment  int
	Experience int
	Credits    float64 // aboard, with the fractions the game keeps
	// Active is 1, or 0 once EXTERN has deleted an idle trader.
	Active int

	raw [RecordSize]byte
}

var playerWords = []struct {
	off int
	get func(*Player) *int
}{
	{PlayerLastOn, func(p *Player) *int { return &p.LastOn }},
	{PlayerKilledBy, func(p *Player) *int { return &p.KilledBy }},
	{PlayerTurns, func(p *Player) *int { return &p.Turns }},
	{PlayerShields, func(p *Player) *int { return &p.Shields }},
	{PlayerSector, func(p *Player) *int { return &p.Sector }},
	{PlayerFighters, func(p *Player) *int { return &p.Fighters }},
	{PlayerHolds, func(p *Player) *int { return &p.Holds }},
	{PlayerFuelOre, func(p *Player) *int { return &p.FuelOre }},
	{PlayerOrganics, func(p *Player) *int { return &p.Organics }},
	{PlayerEquipment, func(p *Player) *int { return &p.Equipment }},
	{PlayerBlownUp, func(p *Player) *int { return &p.BlownUp }},
	{PlayerCorp, func(p *Player) *int { return &p.Corp }},
	{PlayerColonists, func(p *Player) *int { return &p.Colonists }},
	{PlayerLastSector, func(p *Player) *int { return &p.LastSector }},
	{PlayerExperience, func(p *Player) *int { return &p.Experience }},
	{PlayerActive, func(p *Player) *int { return &p.Active }},
}

// DecodePlayer decodes a player record.
func DecodePlayer(b []byte) Player {
	p := Player{Name: PString(b[PlayerName : PlayerName+NameMax+1]),
		BBSName:   PString(b[PlayerBBSName : PlayerBBSName+NameMax+1]),
		Alignment: Int16(b, PlayerAlignment), Credits: Real48(b[PlayerCredits:])}
	copy(p.raw[:], b)
	for _, f := range playerWords {
		*f.get(&p) = Word(b, f.off)
	}
	return p
}

// Encode is the record with p's fields written over the bytes it was
// decoded from.
func (p Player) Encode() ([]byte, error) {
	b := p.raw[:]
	for _, f := range playerWords {
		if err := putWord(b, f.off, *f.get(&p)); err != nil {
			return nil, err
		}
	}
	if err := putInt16(b, PlayerAlignment, p.Alignment); err != nil {
		return nil, err
	}
	if err := putPString(b[PlayerName:], NameMax, p.Name); err != nil {
		return nil, err
	}
	if err := putPString(b[PlayerBBSName:], NameMax, p.BBSName); err != nil {
		return nil, err
	}
	putReal48(b[PlayerCredits:], p.Credits)
	return b, nil
}

// MaxSectors is the most sectors a 1.03d universe has.
const MaxSectors = 1000

// InSector is the sector the player is in. A ship left overnight in a
// citadel (R, "Remain here overnight") is recorded at its planet's
// sector plus 1,000 until the next login (registered 1.03d, December
// 2026 probes: 1400 for sector 400; 1117 once the planet jumped to 117).
func (p Player) InSector() int {
	if p.Sector > MaxSectors {
		return p.Sector - MaxSectors
	}
	return p.Sector
}

// Ships are the ship records: SHIPFILE.DAT's 115-byte records, one a
// player at the player's record number.
var Ships = Kind[Ship]{Table{File: ShipFile, Size: ShipSize, First: 2, Last: 151}, DecodeShip, Ship.Encode}

// ShipSize is a ship record's size.
const ShipSize = 115

// Ship record fields, mapped by buying each item at the StarDock's
// Hardware Emporium and diffing the record; the name and maker by
// christening ships and reading the info display.
const (
	ShipName   = 0  // String[41]: the name the player christened it
	ShipPorted = 77 // word: times docked
	// ShipKills is ships this ship destroyed, traders' and aliens'
	// (the 1.x source's kill routines add 1 for either); a new ship
	// starts at 0. Not 79, the high word of Ported: in a real game a
	// player's ship there read 0 and here 2 after two kills.
	ShipKills    = 95  // word
	ShipClassNum = 81  // word: the class, SHIPSTAT.DAT's record
	ShipMakerNum = 83  // word: the maker, an index into Makers
	ShipCloaks   = 87  // word
	ShipScanner  = 89  // word: 1 density, 2 holographic
	ShipGenesis  = 91  // word
	ShipMines    = 93  // word
	ShipBeacons  = 97  // word
	ShipAtomic   = 101 // word
	ShipCorbo    = 103 // word
	ShipProbes   = 105 // word
	ShipDisrupt  = 107 // word
	ShipPsychic  = 109 // word: 1 when installed
	ShipPlanScan = 111 // word: 1 when installed
)

// Scanner kinds (Ship.Scanner).
const (
	ScannerNone    = 0
	ScannerDensity = 1
	ScannerHolo    = 2
)

// Ship is a ship record.
type Ship struct {
	Name          string
	Ported, Kills int
	Class         int // the ship class, a record of ShipClasses
	Maker         int // an index into Makers
	Cloaks        int
	Scanner       int // ScannerNone, ScannerDensity or ScannerHolo
	Genesis       int
	Mines         int
	Beacons       int
	Atomic        int
	Corbomite     int
	Probes        int
	Disruptors    int
	PsychicProbe  int // 1 when installed
	PlanetScanner int // 1 when installed

	raw [ShipSize]byte
}

var shipWords = []struct {
	off int
	get func(*Ship) *int
}{
	{ShipPorted, func(s *Ship) *int { return &s.Ported }},
	{ShipKills, func(s *Ship) *int { return &s.Kills }},
	{ShipClassNum, func(s *Ship) *int { return &s.Class }},
	{ShipMakerNum, func(s *Ship) *int { return &s.Maker }},
	{ShipCloaks, func(s *Ship) *int { return &s.Cloaks }},
	{ShipScanner, func(s *Ship) *int { return &s.Scanner }},
	{ShipGenesis, func(s *Ship) *int { return &s.Genesis }},
	{ShipMines, func(s *Ship) *int { return &s.Mines }},
	{ShipBeacons, func(s *Ship) *int { return &s.Beacons }},
	{ShipAtomic, func(s *Ship) *int { return &s.Atomic }},
	{ShipCorbo, func(s *Ship) *int { return &s.Corbomite }},
	{ShipProbes, func(s *Ship) *int { return &s.Probes }},
	{ShipDisrupt, func(s *Ship) *int { return &s.Disruptors }},
	{ShipPsychic, func(s *Ship) *int { return &s.PsychicProbe }},
	{ShipPlanScan, func(s *Ship) *int { return &s.PlanetScanner }},
}

// DecodeShip decodes a ship record.
func DecodeShip(b []byte) Ship {
	s := Ship{Name: PString(b[ShipName : ShipName+NameMax+1])}
	copy(s.raw[:], b)
	for _, f := range shipWords {
		*f.get(&s) = Word(b, f.off)
	}
	return s
}

// Encode is the record with s's fields written over the bytes it was
// decoded from.
func (s Ship) Encode() ([]byte, error) {
	b := s.raw[:]
	if err := putPString(b[ShipName:], NameMax, s.Name); err != nil {
		return nil, err
	}
	for _, f := range shipWords {
		if err := putWord(b, f.off, *f.get(&s)); err != nil {
			return nil, err
		}
	}
	return b, nil
}
