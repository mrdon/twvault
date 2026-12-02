// Package tw103d decodes TradeWars 2002 v1.03d's data file I/O into
// events, on top of the text parsers every version shares.
//
// TWDATA.DAT holds 126-byte records: a game record at 0, another at 126,
// players from 252 (player N at N*126, up to 19152), then sectors
// (sector N at 19026 + N*126) and ports. Only the logged-in player's own
// record is decoded: everything else in the file is hidden from the
// player, and decoding it would break fog of war.
package tw103d

import (
	"encoding/binary"
	"reflect"
	"strings"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/internal/events/twtext"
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

// Decoder is the 1.03d decoder.
type Decoder struct {
	twtext.Decoder
	player string
	off    int64  // the player's record, once seen; 0 before
	rec    []byte // the player's record as last read or written
	sent   *events.Status
}

// New returns a decoder for the BBS user player.
func New(player string) *Decoder { return &Decoder{player: player} }

// File watches TWDATA.DAT for the player's record.
func (d *Decoder) File(op events.FileOp) {
	if !strings.EqualFold(baseName(op.Name), "TWDATA.DAT") {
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

// Turn adds a status event when the player's record has changed.
func (d *Decoder) Turn(t *events.Turn) []events.Semantic {
	out := d.Decoder.Turn(t)
	if d.rec == nil {
		return out
	}
	s := Status(d.rec)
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
		Sector:       events.Ptr(w(offSector)),
		Turns:        events.Ptr(w(offTurns)),
		Credits:      events.Ptr(int64(events.Real48(rec[offCredits:]))),
		Holds:        &holds,
		HoldsEmpty:   events.Ptr(holds - cargo.FuelOre - cargo.Organics - cargo.Equipment - col),
		Cargo:        &cargo,
		Colonists:    &col,
		Fighters:     events.Ptr(w(offFighters)),
		Alignment:    events.Ptr(int(int16(w(offAlignment)))),
		Experience:   events.Ptr(w(offExperience)),
		Corp:         events.Ptr(w(offCorp)),
		TimesBlownUp: events.Ptr(w(offBlownUp)),
	}
	s.Source = events.SourceFile
	return s
}

func baseName(name string) string {
	if i := strings.LastIndexAny(name, `\/:`); i >= 0 {
		return name[i+1:]
	}
	return name
}
