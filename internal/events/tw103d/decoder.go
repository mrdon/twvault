// Package tw103d decodes TradeWars 2002 v1.03d's data file I/O into
// events, on top of the text parsers every version shares.
//
// The files' layout is package twdata's. The decoder watches TWDATA.DAT
// for the player's record and SHIPFILE.DAT for their ship's, at the
// same record number. Only the logged-in player's own records are
// decoded: everything else in the files is hidden from the player, and
// decoding it would break fog of war. The one exception is the
// universe's warps, which any player can map with the course plotter:
// they are read once as the session starts (warpmap.go). SHIPSTAT.DAT, the ship classes'
// stats, is the shipyard's public catalog; the status carries the
// player's class's limits from it. The class names are the program's
// (a game may rename them), read once from TW2002.EXE.
//
// The game reads both records at login, before its first command
// prompt, so the status sent by then is everything the info display (I)
// shows: nobody needs to type I to fill a helper's view.
package tw103d

import (
	"bytes"
	"reflect"
	"strings"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/internal/events/twtext"
	"github.com/mrdon/twvault/internal/tw103d/ships"
	"github.com/mrdon/twvault/internal/tw103d/twdata"
)

// Versions this decoder handles.
var Versions = []string{"1.03d"}

func init() {
	events.Register(func(s events.Session) events.Decoder { return newFor(s) }, Versions...)
}

// newFor makes the decoder for a session: the game's class names, and
// the universe's warps (warpmap.go), from its directory.
func newFor(s events.Session) *Decoder {
	d := New(s.Player)
	if s.Dir != "" {
		// Unreadable (no program there): the stock names.
		if names, err := ships.Names(s.Dir); err == nil {
			d.classes = names
		}
		d.warps = readWarpMap(s.Dir)
	}
	return d
}

// Decoder is the 1.03d decoder.
type Decoder struct {
	twtext.Decoder
	player string
	n      int                // the player's record number, once seen; 0 before
	rec    []byte             // the player's record as last read or written
	ship   []byte             // the player's ship record, nil before it is seen
	stats  []twdata.ShipClass // SHIPSTAT.DAT, once read whole
	// statBuf gathers SHIPSTAT.DAT: the game reads it a record at a
	// time. statHave marks the bytes read so far.
	statBuf, statHave []byte
	classes           [ships.Classes]string // the class names the game shows
	sent              *events.Status
	warps             *events.WarpMap // the universe's warps, until sent (warpmap.go)
}

// New returns a decoder for the BBS user player, in a game with the
// stock class names.
func New(player string) *Decoder { return &Decoder{player: player, classes: ships.StockNames} }

// File watches TWDATA.DAT for the player's record, and SHIPFILE.DAT
// for their ship's.
func (d *Decoder) File(op events.FileOp) {
	name := baseName(op.Name)
	switch {
	case strings.EqualFold(name, twdata.StatsFile):
		d.statFile(op)
	case strings.EqualFold(name, twdata.ShipFile):
		d.shipFile(op)
	case strings.EqualFold(name, twdata.DataFile):
		d.dataFile(op)
	}
}

// dataFile keeps the player's record. Reads may span many records (the
// game scans all players at login); it looks at each whole player
// record in range.
func (d *Decoder) dataFile(op events.FileOp) {
	t := twdata.Players.Table
	size := int64(t.Size)
	first := max(int((op.Off-t.Base+size-1)/size), t.First)
	last := min(int((op.Off+int64(len(op.Data))-t.Base)/size)-1, t.Last)
	for n := first; n <= last; n++ {
		o := t.Offset(n) - op.Off
		rec := op.Data[o : o+size]
		if d.n == 0 && strings.EqualFold(twdata.DecodePlayer(rec).BBSName, d.player) {
			d.n = n
		}
		if n == d.n {
			d.rec = append(d.rec[:0], rec...)
		}
	}
}

// statFile gathers SHIPSTAT.DAT's reads, and decodes it once every
// byte has been read (or written: a sysop's edit).
func (d *Decoder) statFile(op events.FileOp) {
	size := int64(twdata.StatsSize)
	if d.statBuf == nil {
		d.statBuf, d.statHave = make([]byte, size), make([]byte, size)
	}
	for i, b := range op.Data {
		if o := op.Off + int64(i); o >= 0 && o < size {
			d.statBuf[o], d.statHave[o] = b, 1
		}
	}
	if !bytes.Contains(d.statHave, []byte{0}) {
		d.stats = twdata.ShipClasses.All(d.statBuf)
	}
}

// shipFile keeps the player's ship record, once the player's record
// says which it is.
func (d *Decoder) shipFile(op events.FileOp) {
	if d.n == 0 {
		return
	}
	o, size := twdata.Ships.Offset(d.n), int64(twdata.Ships.Size)
	if op.Off <= o && o+size <= op.Off+int64(len(op.Data)) {
		d.ship = append(d.ship[:0], op.Data[o-op.Off:o-op.Off+size]...)
	}
}

// Turn adds a status event when the player's record has changed.
func (d *Decoder) Turn(t *events.Turn) []events.Semantic {
	out := append(d.warpMapOnce(), d.Decoder.Turn(t)...)
	if d.rec == nil {
		return out
	}
	s := Status(d.rec)
	if d.ship != nil {
		sh := twdata.DecodeShip(d.ship)
		s.Ship, s.ShipType = sh.Name, sh.Type(d.classes[:])
		s.Gear = Gear(d.ship)
		if sh.Class < len(d.stats) {
			s.ShipLimits = Limits(d.stats[sh.Class])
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
	p := twdata.DecodePlayer(rec)
	cargo := events.Cargo{FuelOre: p.FuelOre, Organics: p.Organics, Equipment: p.Equipment}
	holds, col := p.Holds, p.Colonists
	s := &events.Status{
		Trader:       p.Name,
		Rank:         p.Rank(),
		Sector:       events.Ptr(p.InSector()),
		Turns:        events.Ptr(p.Turns),
		Credits:      events.Ptr(int64(p.Credits)),
		Holds:        &holds,
		HoldsEmpty:   events.Ptr(holds - cargo.FuelOre - cargo.Organics - cargo.Equipment - col),
		Cargo:        &cargo,
		Colonists:    &col,
		Fighters:     events.Ptr(p.Fighters),
		Shields:      events.Ptr(p.Shields),
		Alignment:    events.Ptr(p.Alignment),
		Experience:   events.Ptr(p.Experience),
		Corp:         events.Ptr(p.Corp),
		TimesBlownUp: events.Ptr(p.BlownUp),
	}
	s.Source = events.SourceFile
	return s
}

// Gear decodes a ship record's equipment.
func Gear(rec []byte) *events.Gear {
	sh := twdata.DecodeShip(rec)
	g := &events.Gear{
		Mines:            sh.Mines,
		Beacons:          sh.Beacons,
		GenesisTorpedoes: sh.Genesis,
		EtherProbes:      sh.Probes,
		AtomicDetonators: sh.Atomic,
		Corbomite:        sh.Corbomite,
		Cloaks:           sh.Cloaks,
		MineDisruptors:   sh.Disruptors,
		PsychicProbe:     sh.PsychicProbe != 0,
		PlanetScanner:    sh.PlanetScanner != 0,
	}
	switch sh.Scanner {
	case twdata.ScannerDensity:
		g.Scanner = "density"
	case twdata.ScannerHolo:
		g.Scanner = "holo"
	}
	return g
}

// Limits are a ship class's, from its SHIPSTAT.DAT record.
func Limits(c twdata.ShipClass) *events.ShipLimits {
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
