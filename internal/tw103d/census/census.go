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
// It is a thin read of everything over package twdata, which knows the
// files' layout (testdata holds a universe made to map it).
package census

import (
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/mrdon/twvault/internal/tw103d/twdata"
)

// The files read.
const (
	DataFile = twdata.DataFile
	BankFile = twdata.BankFile
	ShipFile = twdata.ShipFile
)

// Sectors is the universe's size: 1.03d's is always 1000.
const Sectors = twdata.MaxSectors

// Owner is who owns fighters or a planet.
type Owner = twdata.Owner

// Player is a trader.
type Player struct {
	Index      int    // record index: the owner number of what they own
	Name       string // the trader name
	BBSName    string // the caller's name, as the BBS passed it
	Corp       int
	Credits    int64 // aboard
	Bank       int64 // in the Galactic Bank
	Experience int64
	// Alignment is the record's signed alignment: 0 or more is good
	// (twdata.GoodRanks), below 0 evil.
	Alignment int
	// ShipType is the ship's class (twdata.ShipClasses' record, named
	// by package ships), or -1 when the ship file wasn't read.
	ShipType int
	// ShipKills is ships the current ship destroyed, traders' and
	// aliens' (twdata.ShipKills): 0 for a new ship.
	ShipKills int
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
	// Colonists are its colonists in 1,000s, as of the last landing
	// (twdata.Planet.Workers).
	Colonists int
}

// Census is the universe as its files hold it.
type Census struct {
	Day      int
	Players  []Player
	Fighters []Fighters // sectors with fighters, in sector order
	Planets  []Planet
}

// Read takes the census of the game in dir. A missing bank file is an
// empty bank (nobody has used it yet); a missing ship file leaves ship
// types unknown.
func Read(dir string) (*Census, error) {
	data, err := os.ReadFile(filepath.Join(dir, DataFile))
	if err != nil {
		return nil, err
	}
	bank, err := os.ReadFile(filepath.Join(dir, BankFile))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	c, err := Parse(data, bank)
	if err != nil {
		return nil, err
	}
	ships, err := os.ReadFile(filepath.Join(dir, ShipFile))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	c.Ships(ships)
	return c, nil
}

// Ships reads each player's ship type from the ship file's contents
// (nil: unknown, -1).
func (c *Census) Ships(file []byte) {
	for i := range c.Players {
		p := &c.Players[i]
		p.ShipType = -1
		if s, ok := twdata.Ships.At(file, p.Index); ok {
			p.ShipType, p.ShipKills = s.Class, s.Kills
		}
	}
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
	if int64(len(data)) < twdata.Planets.End() {
		return nil, fmt.Errorf("census: %s is %d bytes, too short for 1.03d", DataFile, len(data))
	}
	game, _ := twdata.Games.At(data, 0)
	c := &Census{Day: game.Day}
	for i, r := range twdata.Players.All(data) {
		n := twdata.Players.First + i
		name := strings.TrimSpace(r.Name)
		if name == "" {
			continue
		}
		p := Player{Index: n, Name: name, BBSName: strings.TrimSpace(r.BBSName), Corp: r.Corp,
			Experience: int64(r.Experience), Credits: twdata.Credits(r.Credits),
			Alignment: r.Alignment, ShipType: -1}
		if b, ok := twdata.Bank.At(bank, n); ok {
			p.Bank = twdata.Credits(b)
		}
		c.Players = append(c.Players, p)
	}
	for i, r := range twdata.Sectors.All(data) {
		if r.Fighters == 0 {
			continue
		}
		c.Fighters = append(c.Fighters, Fighters{Sector: twdata.Sectors.First + i, Count: r.Fighters,
			Owner: r.Owner, Mode: r.Mode.String()})
	}
	for i, r := range twdata.Planets.All(data) {
		if !r.Used() {
			continue
		}
		c.Planets = append(c.Planets, Planet{Number: twdata.Planets.First + i, Name: strings.TrimSpace(r.Name),
			Sector: r.Sector, Owner: r.Owner, Citadel: r.Level(c.Day), Treasury: twdata.Credits(r.Treasury),
			Colonists: r.Workers[0] + r.Workers[1] + r.Workers[2]})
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
