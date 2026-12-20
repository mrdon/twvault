package twdata

// The universe's records in TWDATA.DAT, after the players: the sectors
// (sector N at 19026 + N*126), the ports, then the planets (planet N at
// 195426 + N*126). Mapped on the emulator by deploying fighters, making
// planets, building citadels and moving credits, and diffing the files
// (package census's testdata holds a universe made that way). No port
// field is mapped yet.

// Sectors are the sector records: 1.03d's universes always have 1000.
var Sectors = Kind[Sector]{Table{File: DataFile, Size: RecordSize, Base: 19026, First: 1, Last: MaxSectors},
	DecodeSector, Sector.Encode}

// Sector record fields.
const (
	SectorWarps    = 84  // 6 words: the warps out, 0 for none
	SectorFighters = 104 // word
	SectorOwner    = 110 // int16: the fighters' owner (Owner)
	SectorMode     = 118 // word: the fighters' mode (Mode)
)

// Owner is who owns fighters or a planet. The file keeps one number: a
// player's record number, -(10+N) for corporation N, and -1 to -10 for
// the game's aliens (the Ferrengi are -1).
type Owner struct {
	Player int // the player's record number, 0 if not a player
	Corp   int // the corporation's number, 0 if not a corporation
}

// OwnerOf decodes an owner number.
func OwnerOf(v int) Owner {
	switch {
	case v > 0:
		return Owner{Player: v}
	case v <= -11:
		return Owner{Corp: -v - 10}
	}
	return Owner{}
}

// number encodes o, keeping was (the number as stored) when it already
// means o: an alien's number decodes to no owner and must survive.
func (o Owner) number(was int) int {
	switch {
	case OwnerOf(was) == o:
		return was
	case o.Player > 0:
		return o.Player
	case o.Corp > 0:
		return -o.Corp - 10
	}
	return 0
}

// Mode is how deployed fighters behave.
type Mode int

// Fighter modes, as stored.
const (
	Defensive Mode = 0
	Toll      Mode = 1
	Offensive Mode = 2
)

func (m Mode) String() string {
	switch m {
	case Toll:
		return "toll"
	case Offensive:
		return "offensive"
	}
	return "defensive"
}

// Sector is a sector record: the fighters deployed in it.
type Sector struct {
	Fighters int
	Owner    Owner
	Mode     Mode

	raw [RecordSize]byte
}

// DecodeSector decodes a sector record.
func DecodeSector(b []byte) Sector {
	s := Sector{Fighters: Word(b, SectorFighters),
		Owner: OwnerOf(Int16(b, SectorOwner)), Mode: Mode(Word(b, SectorMode))}
	copy(s.raw[:], b)
	return s
}

// Warps is the sectors the sector warps to, in the record's order. Read
// from the record's bytes, not a field: nothing writes warps, which
// BIGBANG sets once for the game.
func (s Sector) Warps() []int {
	var out []int
	for i := range 6 {
		if w := Word(s.raw[:], SectorWarps+2*i); w > 0 && w <= MaxSectors {
			out = append(out, w)
		}
	}
	return out
}

// Encode is the record with s's fields written over the bytes it was
// decoded from.
func (s Sector) Encode() ([]byte, error) {
	b := s.raw[:]
	return b, firstErr(putWord(b, SectorFighters, s.Fighters),
		putInt16(b, SectorOwner, s.Owner.number(Int16(b, SectorOwner))),
		putWord(b, SectorMode, int(s.Mode)))
}

// Planets are the planet records. Unused ones say "Unused Planet
// Record" and have no sector.
var Planets = Kind[Planet]{Table{File: DataFile, Size: RecordSize, Base: 195426, First: 1, Last: MaxPlanets},
	DecodePlanet, Planet.Encode}

// MaxPlanets is the planet records TWDATA.DAT holds.
const MaxPlanets = 150

// Planet record fields.
const (
	PlanetName     = 0   // String[41]
	PlanetWorkers  = 86  // 3 words: colonists making fuel ore, organics and equipment, in 1,000s
	PlanetCitadel  = 110 // word: the citadel level plus one, 0 for no planet
	PlanetSector   = 112 // word
	PlanetBuilt    = 114 // word: the day a citadel level being built is done, 0: none
	PlanetOwner    = 116 // int16: an owner (Owner)
	PlanetTreasury = 120 // Real48: the citadel's treasury
)

// Planet is a planet record.
type Planet struct {
	Name string
	// Citadel is the citadel level the record shows: -1 in an unused
	// record, 0 for a planet without one. See Level.
	Citadel  int
	Sector   int // 0 in an unused record
	Built    int // the day a level being built is done, 0 for none
	Owner    Owner
	Treasury float64
	// Workers are the colonists making fuel ore, organics and
	// equipment, in 1,000s (the planet display's). The game grows them
	// when someone next lands, so they lag a planet left alone.
	Workers [3]int

	raw [RecordSize]byte
}

// DecodePlanet decodes a planet record.
func DecodePlanet(b []byte) Planet {
	p := Planet{Name: PString(b[PlanetName : PlanetName+NameMax+1]),
		Citadel: Word(b, PlanetCitadel) - 1, Sector: Word(b, PlanetSector), Built: Word(b, PlanetBuilt),
		Owner: OwnerOf(Int16(b, PlanetOwner)), Treasury: Real48(b[PlanetTreasury:])}
	for i := range p.Workers {
		p.Workers[i] = Word(b, PlanetWorkers+2*i)
	}
	copy(p.raw[:], b)
	return p
}

// Encode is the record with p's fields written over the bytes it was
// decoded from.
func (p Planet) Encode() ([]byte, error) {
	b := p.raw[:]
	err := firstErr(putPString(b[PlanetName:], NameMax, p.Name),
		putWord(b, PlanetCitadel, p.Citadel+1), putWord(b, PlanetSector, p.Sector),
		putWord(b, PlanetBuilt, p.Built), putInt16(b, PlanetOwner, p.Owner.number(Int16(b, PlanetOwner))),
		putWord(b, PlanetWorkers, p.Workers[0]), putWord(b, PlanetWorkers+2, p.Workers[1]),
		putWord(b, PlanetWorkers+4, p.Workers[2]))
	putReal48(b[PlanetTreasury:], p.Treasury)
	return b, err
}

// Used reports whether the record is a planet.
func (p Planet) Used() bool { return p.Sector != 0 }

// Level is the planet's finished citadel levels on day (Game.Day). The
// game finishes a build when someone next lands; until then the record
// still shows the level before.
func (p Planet) Level(day int) int {
	lv := max(p.Citadel, 0)
	if p.Built != 0 && p.Built <= day {
		lv++
	}
	return lv
}

// Bank is the Galactic Bank's accounts: a Real48 balance a player,
// player N's at (N-1)*6.
var Bank = Kind[float64]{Table{File: BankFile, Size: Real48Size, Base: -Real48Size, First: 1, Last: 151},
	Real48, encodeReal48}

func encodeReal48(v float64) ([]byte, error) {
	b := make([]byte, Real48Size)
	putReal48(b, v)
	return b, nil
}
