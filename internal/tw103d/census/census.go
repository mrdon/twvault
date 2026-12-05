// Package census reads a TradeWars 2002 v1.03d universe's state straight
// from its data files: every trader's money and experience, every
// sector's fighters and every planet, whoever owns them.
//
// It sees everything, so it is for a referee only (twmp's victory
// referee), never for anything a player or a rival acts on: what it
// reads must not reach the event stream (docs/events.md, fog of war),
// a player's screen, or a rival's decisions. That is why it lives
// apart from internal/events.
//
// The layout was mapped on the emulator by deploying fighters, making
// planets, building citadels and moving credits, and diffing the files
// (testdata holds a universe made that way).
package census

import (
	"compress/gzip"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/mrdon/twvault/internal/events"
)

// The files read.
const (
	DataFile = "TWDATA.DAT"
	// BankFile is the Galactic Bank: a Real48 balance a player, player
	// N's at (N-1)*6.
	BankFile = "GALABANK.DAT"
)

// TWDATA.DAT's 126-byte records: two game records, the players (record
// 2 to 151), the sectors (sector N at 19026 + N*126), the ports, then
// the planets (planet N at 195426 + N*126, 150 of them).
const (
	recLen      = 126
	firstPlayer = 2
	lastPlayer  = 151
	sectorsAt   = 19026
	// Sectors is the universe's size: 1.03d's is always 1000.
	Sectors   = 1000
	planetsAt = 195426
	// MaxPlanets is the planet records the file holds.
	MaxPlanets = 150
	// dayAt is the game's day counter (a word in the second game
	// record), which citadel builds finish against.
	dayAt = 230
)

// Player record fields (as internal/events/tw103d's decoder maps them).
const (
	pName       = 0   // String[41]: the trader name
	pBBSName    = 42  // String[41]: the caller's BBS name
	pCorp       = 106 // word: 0 on none
	pExperience = 118 // word
	pCredits    = 120 // Real48
)

// Sector record fields: the fighters in it.
const (
	sFighters = 104 // word
	sOwner    = 110 // int16: an owner (Owner)
	sMode     = 118 // word: 0 defensive, 1 toll, 2 offensive
)

// Planet record fields.
const (
	plName     = 0   // String[41]
	plCitadel  = 110 // word: the citadel level plus one, 0 for no planet
	plSector   = 112 // word
	plBuilt    = 114 // word: the day a citadel level being built is done, 0: none
	plOwner    = 116 // int16: an owner (Owner)
	plTreasury = 120 // Real48: the citadel's treasury
)

// Owner is who owns fighters or a planet. The file keeps one number: a
// player's record index, -(10+N) for corporation N, and -1 to -10 for
// the game's aliens (the Ferrengi are -1).
type Owner struct {
	Player int // the player's record index, 0 if not a player
	Corp   int // the corporation's number, 0 if not a corporation
}

func ownerOf(v int16) Owner {
	switch {
	case v > 0:
		return Owner{Player: int(v)}
	case v <= -11:
		return Owner{Corp: -int(v) - 10}
	}
	return Owner{}
}

// Player is a trader.
type Player struct {
	Index      int    // record index: the owner number of what they own
	Name       string // the trader name
	BBSName    string // the caller's name, as the BBS passed it
	Corp       int
	Credits    int64 // aboard
	Bank       int64 // in the Galactic Bank
	Experience int64
}

// Fighters are fighters left in a sector.
type Fighters struct {
	Sector int
	Count  int
	Owner  Owner
	Mode   string // defensive, offensive or toll
}

// Planet is a planet.
type Planet struct {
	Number   int
	Name     string
	Sector   int
	Owner    Owner
	Citadel  int // finished levels, 0 for none
	Treasury int64
}

// Census is the universe as its files hold it.
type Census struct {
	Day      int
	Players  []Player
	Fighters []Fighters // sectors with fighters, in sector order
	Planets  []Planet
}

// Read takes the census of the game in dir. A missing bank file is an
// empty bank (nobody has used it yet).
func Read(dir string) (*Census, error) {
	data, err := os.ReadFile(filepath.Join(dir, DataFile))
	if err != nil {
		return nil, err
	}
	bank, err := os.ReadFile(filepath.Join(dir, BankFile))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	return Parse(data, bank)
}

// ReadGzip is Read for a gzipped data file (testdata, archives).
func ReadGzip(data io.Reader, bank []byte) (*Census, error) {
	z, err := gzip.NewReader(data)
	if err != nil {
		return nil, err
	}
	b, err := io.ReadAll(z)
	if err != nil {
		return nil, err
	}
	return Parse(b, bank)
}

// Parse reads the data file's and the bank file's contents.
func Parse(data, bank []byte) (*Census, error) {
	if len(data) < planetsAt+(MaxPlanets+1)*recLen {
		return nil, fmt.Errorf("census: %s is %d bytes, too short for 1.03d", DataFile, len(data))
	}
	c := &Census{Day: int(word(data, dayAt))}
	for i := firstPlayer; i <= lastPlayer; i++ {
		r := data[i*recLen : (i+1)*recLen]
		name := strings.TrimSpace(events.PString(r[pName:]))
		if name == "" {
			continue
		}
		p := Player{Index: i, Name: name, BBSName: strings.TrimSpace(events.PString(r[pBBSName:])),
			Corp: int(word(r, pCorp)), Experience: int64(word(r, pExperience)), Credits: real48(r[pCredits:])}
		if o := (i - 1) * 6; o+6 <= len(bank) {
			p.Bank = real48(bank[o:])
		}
		c.Players = append(c.Players, p)
	}
	for s := 1; s <= Sectors; s++ {
		r := data[sectorsAt+s*recLen:]
		n := int(word(r, sFighters))
		if n == 0 {
			continue
		}
		c.Fighters = append(c.Fighters, Fighters{Sector: s, Count: n, Owner: ownerOf(int16(word(r, sOwner))),
			Mode: mode(word(r, sMode))})
	}
	for n := 1; n <= MaxPlanets; n++ {
		r := data[planetsAt+n*recLen:]
		sector := int(word(r, plSector))
		if sector == 0 {
			continue // an unused record ("Unused Planet Record")
		}
		lv := max(int(word(r, plCitadel))-1, 0)
		// The game finishes a build when someone next lands; until then
		// the record still shows the level before.
		if done := int(word(r, plBuilt)); done != 0 && done <= c.Day {
			lv++
		}
		c.Planets = append(c.Planets, Planet{Number: n, Name: strings.TrimSpace(events.PString(r[plName:])),
			Sector: sector, Owner: ownerOf(int16(word(r, plOwner))), Citadel: lv,
			Treasury: real48(r[plTreasury:])})
	}
	return c, nil
}

// Player returns the player whose BBS name is name (any case), if one
// is in the game.
func (c *Census) Player(name string) (Player, bool) {
	for _, p := range c.Players {
		if strings.EqualFold(p.BBSName, strings.TrimSpace(name)) {
			return p, true
		}
	}
	return Player{}, false
}

func mode(v uint16) string {
	switch v {
	case 1:
		return "toll"
	case 2:
		return "offensive"
	}
	return "defensive"
}

func word(b []byte, at int) uint16 { return binary.LittleEndian.Uint16(b[at:]) }

// real48 is a whole number of credits. The game keeps fractions (from
// trades and interest) and shows them cut off, as here.
func real48(b []byte) int64 { return int64(math.Floor(events.Real48(b) + 1e-6)) }
