// Package tw103d decodes TradeWars 2002 v1.03d's data file I/O into
// events, on top of the text parsers every version shares.
//
// TWDATA.DAT holds 126-byte records: a game record at 0, another at 126,
// players from 252 (player N at N*126, up to 19152), then sectors
// (sector N at 19026 + N*126) and ports. SHIPFILE.DAT holds a 115-byte
// record per player, at the same index: the ship's name and its
// equipment. Only the logged-in player's own records are decoded:
// everything else in the files is hidden from the player, and decoding
// it would break fog of war. SHIPSTAT.DAT, the ship classes' stats, is
// the shipyard's public catalog; the status carries the player's
// class's limits from it.
package tw103d

import (
	"bytes"
	"encoding/binary"
	"reflect"
	"strings"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/internal/events/twtext"
	"github.com/mrdon/twvault/internal/tw103d/ships"
)

// Versions this decoder handles.
var Versions = []string{"1.03d"}

func init() {
	events.Register(func(s events.Session) events.Decoder { return New(s.Player) }, Versions...)
}

const (
	recLen     = 126
	playersOff = 126   // records before this are game records
	playersEnd = 19152 // sector 1's record; players come before
)

// Player record fields, as offsets into the record. Mapped by comparing
// records with the info (I) display while moving, trading and patching
// single fields; unlisted bytes are unknown.
const (
	offName       = 0   // String[41]: the trader name (maybe an alias)
	offBBSName    = 42  // String[41]: the BBS user name
	offTurns      = 88  // word
	offShields    = 90  // word
	offSector     = 92  // word
	offFighters   = 94  // word
	offHolds      = 96  // word
	offFuelOre    = 98  // word
	offOrganics   = 100 // word
	offEquipment  = 102 // word
	offBlownUp    = 104 // word
	offCorp       = 106 // word: 0 when on no corp
	offColonists  = 108 // word
	offLastSector = 114 // word: the sector moved from (unused)
	offAlignment  = 116 // int16
	offExperience = 118 // word
	offCredits    = 120 // Real48
)

// Ship record fields (SHIPFILE.DAT), mapped by buying each item at the
// StarDock's Hardware Emporium and diffing the record.
const (
	shipLen         = 115
	offShipPorted   = 77  // word: times docked (unused)
	offShipKills    = 79  // word (unused)
	offShipClass    = 81  // word: the class, SHIPSTAT.DAT's record
	offShipCloaks   = 87  // word
	offShipScanner  = 89  // word: 1 density, 2 holographic
	offShipGenesis  = 91  // word
	offShipMines    = 93  // word
	offShipBeacons  = 97  // word
	offShipAtomic   = 101 // word
	offShipCorbo    = 103 // word
	offShipProbes   = 105 // word
	offShipDisrupt  = 107 // word
	offShipPsychic  = 109 // word: 1 when installed
	offShipPlanScan = 111 // word: 1 when installed
)

// Decoder is the 1.03d decoder.
type Decoder struct {
	twtext.Decoder
	player string
	off    int64                       // the player's record, once seen; 0 before
	rec    []byte                      // the player's record as last read or written
	ship   []byte                      // the player's ship record, nil before it is seen
	stats  *[ships.Classes]ships.Stats // SHIPSTAT.DAT, once read whole
	// statBuf gathers SHIPSTAT.DAT: the game reads it a record at a
	// time. statHave marks the bytes read so far.
	statBuf, statHave []byte
	sent              *events.Status
}

// New returns a decoder for the BBS user player.
func New(player string) *Decoder { return &Decoder{player: player} }

// File watches TWDATA.DAT for the player's record, and SHIPFILE.DAT
// for their ship's.
func (d *Decoder) File(op events.FileOp) {
	name := baseName(op.Name)
	if strings.EqualFold(name, ships.StatsFile) {
		d.statFile(op)
		return
	}
	if strings.EqualFold(name, "SHIPFILE.DAT") {
		d.shipFile(op)
		return
	}
	if !strings.EqualFold(name, "TWDATA.DAT") {
		return
	}
	// Reads may span many records (the game scans all players at
	// login); look at each whole player record in range.
	first := max(op.Off, playersOff)
	if r := first % recLen; r != 0 {
		first += recLen - r
	}
	for o := first; o+recLen <= min(op.Off+int64(len(op.Data)), playersEnd); o += recLen {
		rec := op.Data[o-op.Off : o-op.Off+recLen]
		if d.off == 0 && strings.EqualFold(events.PString(rec[offBBSName:offBBSName+42]), d.player) {
			d.off = o
		}
		if o == d.off {
			d.rec = append(d.rec[:0], rec...)
		}
	}
}

// statFile gathers SHIPSTAT.DAT's reads, and decodes it once every
// byte has been read (or written: a sysop's edit).
func (d *Decoder) statFile(op events.FileOp) {
	size := int64(ships.StatsSize)
	if d.statBuf == nil {
		d.statBuf, d.statHave = make([]byte, size), make([]byte, size)
	}
	for i, b := range op.Data {
		if o := op.Off + int64(i); o >= 0 && o < size {
			d.statBuf[o], d.statHave[o] = b, 1
		}
	}
	if !bytes.Contains(d.statHave, []byte{0}) {
		if st, err := ships.DecodeStats(d.statBuf); err == nil {
			d.stats = &st
		}
	}
}

// shipFile keeps the player's ship record, once the player's record
// says which it is.
func (d *Decoder) shipFile(op events.FileOp) {
	if d.off == 0 {
		return
	}
	o := d.off / recLen * shipLen
	if op.Off <= o && o+shipLen <= op.Off+int64(len(op.Data)) {
		d.ship = append(d.ship[:0], op.Data[o-op.Off:o-op.Off+shipLen]...)
	}
}

// Turn adds a status event when the player's record has changed.
func (d *Decoder) Turn(t *events.Turn) []events.Semantic {
	out := d.Decoder.Turn(t)
	if d.rec == nil {
		return out
	}
	s := Status(d.rec)
	if d.ship != nil {
		s.Gear = Gear(d.ship)
		if c := int(binary.LittleEndian.Uint16(d.ship[offShipClass:])); d.stats != nil && c < ships.Classes {
			s.ShipLimits = Limits(d.stats[c])
		}
	}
	if *s.Sector == 0 { // a new player's record, not yet in the game
		return out
	}
	if d.sent != nil && reflect.DeepEqual(s, d.sent) {
		return out
	}
	d.sent = s
	c := *s
	return append([]events.Semantic{&c}, out...)
}

// Status decodes a player record.
func Status(rec []byte) *events.Status {
	w := func(off int) int { return int(binary.LittleEndian.Uint16(rec[off:])) }
	cargo := events.Cargo{FuelOre: w(offFuelOre), Organics: w(offOrganics),
		Equipment: w(offEquipment)}
	holds, col := w(offHolds), w(offColonists)
	s := &events.Status{
		Trader:       events.PString(rec[offName : offName+42]),
		Sector:       events.Ptr(sector(w(offSector))),
		Turns:        events.Ptr(w(offTurns)),
		Credits:      events.Ptr(int64(events.Real48(rec[offCredits:]))),
		Holds:        &holds,
		HoldsEmpty:   events.Ptr(holds - cargo.FuelOre - cargo.Organics - cargo.Equipment - col),
		Cargo:        &cargo,
		Colonists:    &col,
		Fighters:     events.Ptr(w(offFighters)),
		Shields:      events.Ptr(w(offShields)),
		Alignment:    events.Ptr(int(int16(w(offAlignment)))),
		Experience:   events.Ptr(w(offExperience)),
		Corp:         events.Ptr(w(offCorp)),
		TimesBlownUp: events.Ptr(w(offBlownUp)),
	}
	s.Source = events.SourceFile
	return s
}

// sector is the sector a record's sector word stands for. A ship left
// overnight in a citadel (R, "Remain here overnight") is recorded at its
// planet's sector plus 1,000 until the next login (registered 1.03d,
// December 2026 probes: 1400 for sector 400; 1117 once the planet
// jumped to 117). 1.03d's universes have at most 1,000 sectors.
func sector(w int) int {
	if w > 1000 {
		return w - 1000
	}
	return w
}

// Gear decodes a ship record's equipment.
func Gear(rec []byte) *events.Gear {
	w := func(off int) int { return int(binary.LittleEndian.Uint16(rec[off:])) }
	g := &events.Gear{
		Mines:            w(offShipMines),
		Beacons:          w(offShipBeacons),
		GenesisTorpedoes: w(offShipGenesis),
		EtherProbes:      w(offShipProbes),
		AtomicDetonators: w(offShipAtomic),
		Corbomite:        w(offShipCorbo),
		Cloaks:           w(offShipCloaks),
		MineDisruptors:   w(offShipDisrupt),
		PsychicProbe:     w(offShipPsychic) != 0,
		PlanetScanner:    w(offShipPlanScan) != 0,
	}
	switch w(offShipScanner) {
	case 1:
		g.Scanner = "density"
	case 2:
		g.Scanner = "holo"
	}
	return g
}

// Limits are a ship class's, from its SHIPSTAT.DAT record.
func Limits(c ships.Stats) *events.ShipLimits {
	return &events.ShipLimits{Holds: c.MaxHolds, Fighters: c.MaxFighters, Shields: c.MaxShields,
		Mines: c.MaxMines, Beacons: c.MaxBeacons, GenesisTorpedoes: c.MaxGenesis,
		FightersPerAttack: c.MaxAttack, HoloScanner: c.LongRange, PlanetScanner: c.PlanetScan,
		TransWarp: c.TransWarp}
}

func baseName(name string) string {
	if i := strings.LastIndexAny(name, `\/:`); i >= 0 {
		return name[i+1:]
	}
	return name
}
