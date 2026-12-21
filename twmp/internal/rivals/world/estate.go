package world

import (
	"encoding/json"
	"math"
	"slices"

	"github.com/mrdon/twvault/internal/events"
)

// Estate is the rival's planets, as its own landings showed them
// (planet and treasury events; fog of war: only its own), the capital
// (its first Genesis planet, victories.md), and its standing with the
// Federation. It survives the night in memory.
type Estate struct {
	Planets []*Planet `json:"planets,omitempty"`
	// Capital is the name and sector of the first planet the rival made.
	Capital       string `json:"capital,omitempty"`
	CapitalSector int    `json:"capital_sector,omitempty"`
	// Commissioned: the Federation granted the rival a commission (the
	// Imperial StarShip's condition).
	Commissioned bool `json:"commissioned,omitempty"`
	// Underground is the StarDock Underground's password, as the
	// Tavern's grimy trader told it (goals/bounty.go); empty when not
	// known, or forgotten when the door refused it.
	Underground string `json:"underground,omitempty"`
	// Site is the sector chosen for the next planet; the back-door test
	// (World.Confirmed, World.Backdoor) is shared with hiding places.
	Site int `json:"site,omitempty"`
	// Lost is planets that showed another owner when landed on.
	Lost []string `json:"lost,omitempty"`
	// Abandoned is planets still its own that someone found (found.go):
	// it invests nothing more in them. Intruded is the last sign of
	// another trader at each sector holding one of its planets.
	Abandoned []*Planet     `json:"abandoned,omitempty"`
	Intruded  map[int]*Raid `json:"intruded,omitempty"`
	// Drive: the ship flown has a TransWarp drive (transwarp.go);
	// Beacons the rival's fighters left as TransWarp beacons, by
	// sector.
	Drive   bool        `json:"drive,omitempty"`
	Beacons map[int]int `json:"beacons,omitempty"`
	// Gate is the sector by Terra with its beacon, once set (Gate);
	// Vanished the beacons that were gone when it jumped to them.
	Gate     int          `json:"gate,omitempty"`
	Vanished map[int]bool `json:"vanished,omitempty"`
	// Sales is the credits its planets' products sold for, ever, and
	// Interest its treasuries' nightly interest as it reckons it: the
	// season's income split (goals/sell.go).
	Sales    int64 `json:"sales,omitempty"`
	Interest int64 `json:"interest,omitempty"`

	// Prizes is other traders' planets it has seen, and Plunder what
	// raiding them brought it (prizes.go).
	Prizes  []*Prize `json:"prizes,omitempty"`
	Plunder Plunder  `json:"plunder,omitempty"`

	landed  *Planet // the planet the rival is on now, if any
	onPrize *Prize  // the other trader's planet it is on now, if any
	blast   *blast  // a cannon's shot waiting for its sector's display
	// Resting: the rival chose a short day (brain/builder.go); like
	// parking, it ends the day. Not remembered.
	Resting bool `json:"-"`
	// Slept: it ended today asleep in a citadel (goals/remain.go);
	// NoBed: tonight's citadel failed, so the day ends as without one.
	// Not remembered.
	Slept bool `json:"-"`
	// BedFighters is the ship's fighters left on the planet it slept
	// on, to take back in the morning (goals/remain.go).
	BedFighters int  `json:"bed_fighters,omitempty"`
	NoBed       bool `json:"-"`
	// TerraDry is the days (dates) Terra ran out of colonists on the
	// rival, latest last (terra.go).
	TerraDry []string `json:"terra_dry,omitempty"`
}

// Planet is one of the rival's planets, as last displayed, on Seen.
type Planet struct {
	Number    int    `json:"number"`
	Sector    int    `json:"sector"`
	Name      string `json:"name"`
	Class     string `json:"class,omitempty"`
	Citadel   int    `json:"citadel,omitempty"`
	Treasury  int64  `json:"treasury,omitempty"`
	Building  string `json:"building,omitempty"`
	BuildDays int    `json:"build_days,omitempty"`
	Colonists [3]int `json:"colonists"` // thousands, by fuel ore, organics, equipment
	Amount    [3]int `json:"amount"`
	Daily     [3]int `json:"daily"`
	Fighters  int    `json:"fighters,omitempty"`
	Seen      string `json:"seen,omitempty"`
	// Corp is the corporation's number for a corporation's planet (one
	// of the trader's own corporation's, so its too), 0 for its own.
	Corp int `json:"corp,omitempty"`
	// Taken: claimed from another trader (goals/plunder.go), not made.
	Taken bool `json:"taken,omitempty"`
	// Robbed is the day its display last showed the treasury emptied
	// by someone else.
	Robbed string `json:"robbed,omitempty"`
	// The citadel's defences as its display last showed them
	// (goals/fortress.go): the military reaction (level 2 up), the
	// quasar cannon's atmospheric and sector levels (level 3 up; Armed
	// once the display showed them), and the planetary shields.
	Military int  `json:"military,omitempty"`
	Armed    bool `json:"armed,omitempty"`
	Atmos    int  `json:"atmos,omitempty"`
	SectLvl  int  `json:"sect_lvl,omitempty"`
	Shields  int  `json:"shields,omitempty"`
	// Made is the day the rival made or claimed it: signs that it was
	// found count from then (found.go).
	Made string `json:"made,omitempty"`
	// An abandoned planet's: the day it was left and why, whether
	// something is still to be taken off it (Strip) and the trips that
	// took it, and the day a raider last came back to look at it.
	Left    string `json:"left,omitempty"`
	Why     string `json:"why,omitempty"`
	Strip   bool   `json:"strip,omitempty"`
	Trips   int    `json:"trips,omitempty"`
	Visited string `json:"visited,omitempty"`
}

// robbedFrom is the treasury from which a loss is noticed: the
// projection's interest rounding is far below it.
const robbedFrom = 50000

// applyEstate folds in the events about the rival's planets.
func (w *World) applyEstate(typ string, line []byte) {
	defer w.applyPrizes(typ, line)
	w.applyFound(typ, line)
	e := &w.Estate
	switch typ {
	case events.TypePlanet:
		var p events.PlanetInfo
		if json.Unmarshal(line, &p) == nil {
			w.planet(&p)
		}
	case events.TypeTreasury:
		var t events.Treasury
		if json.Unmarshal(line, &t) == nil && e.landed != nil && t.Balance != nil {
			e.landed.Treasury = *t.Balance
		}
	case events.TypeNotice:
		var n events.Notice
		if json.Unmarshal(line, &n) != nil {
			break
		}
		switch {
		case n.Kind == "planet_created" && n.Sector != nil:
			e.Planets = append(e.Planets, &Planet{Sector: *n.Sector, Name: n.Planet, Seen: dayKey(w), Made: dayKey(w)})
			if e.Capital == "" {
				e.Capital, e.CapitalSector = n.Planet, *n.Sector
			}
		case n.Kind == "citadel_building" && e.landed != nil && n.Count != nil:
			e.landed.BuildDays, e.landed.Building = *n.Count, n.Text
		case n.Kind == "planet_destroyed":
			// Its own planet bust (goals/evil.go): the planet is gone,
			// and a planet made only to blow up is no capital.
			w.dropPlanet(n.Planet, n.Sector, false)
		}
	case events.TypeNews:
		// Someone blew up one of its planets: the news names the planet
		// (fog of war: every player reads the news).
		var n events.News
		if json.Unmarshal(line, &n) == nil && n.Kind == "planet_destroyed" && n.Who != w.Status.Trader {
			w.dropPlanet(n.Planet, nil, true)
		}
	case events.TypeDone:
		var d events.Done
		if json.Unmarshal(line, &d) == nil && (d.Action == "liftoff" || d.Action == "move") {
			e.landed = nil
		}
	}
}

// dropPlanet forgets one of the rival's planets by name (and sector,
// when known), counting it Lost when someone else destroyed it. A
// planet it blew up itself was never its capital: the next one is.
func (w *World) dropPlanet(name string, sector *int, lost bool) {
	e := &w.Estate
	i := slices.IndexFunc(e.Planets, func(p *Planet) bool {
		return p.Name == name && (sector == nil || p.Sector == *sector)
	})
	if name == "" || i < 0 {
		return
	}
	if lost {
		e.Lost = append(e.Lost, name)
	}
	if e.Planets[i] == e.landed {
		e.landed = nil
	}
	e.Planets = slices.Delete(e.Planets, i, i+1)
	if e.Capital == name && !lost { // a capital lost to an enemy stays its capital, fallen
		e.Capital, e.CapitalSector = "", 0
		if len(e.Planets) > 0 {
			e.Capital, e.CapitalSector = e.Planets[0].Name, e.Planets[0].Sector
		}
	}
}

// LosePlanet counts one of the rival's planets lost: its fighters
// stopped the rival landing, which they never do to their owner, so
// someone claimed it (and built it to level 2) while it was away.
func (w *World) LosePlanet(p *Planet) {
	s := p.Sector
	w.intrude(s, "")
	w.dropPlanet(p.Name, &s, true)
}

func (w *World) planet(p *events.PlanetInfo) {
	e := &w.Estate
	e.landed = nil
	i := slices.IndexFunc(e.Planets, func(x *Planet) bool {
		// One made today has no number until landed on.
		return p.Number > 0 && x.Number == p.Number || x.Number == 0 && x.Sector == p.Sector && x.Name == p.Name
	})
	var left *Planet // an abandoned planet of its own
	if i < 0 {
		if j := e.abandonedAt(p); j >= 0 {
			left = e.Abandoned[j]
		}
	}
	if p.Owner == "" && i < 0 && left == nil {
		return // no owner shown: not known to be the rival's
	}
	switch {
	case w.Status.Trader == "" && (i >= 0 || left != nil):
		// Waking in its citadel (goals/remain.go), the game shows the
		// planet before anything names the trader: a planet it knows
		// by number and sector is its own, and not lost.
	case w.ownCorp(p.OwnerCorp):
		// Its corporation's planet is its own as well: its members
		// share it. Only once the trader's corporation is known (the
		// ship's info shows it), so another corporation's isn't taken
		// for its own.
	case p.Owner != "" && p.Owner != w.Status.Trader || w.Status.Trader == "":
		if i >= 0 {
			// Claimed while it was away: someone found it (found.go).
			w.intrude(p.Sector, p.Owner)
			e.Lost = append(e.Lost, e.Planets[i].Name)
			e.Planets = slices.Delete(e.Planets, i, i+1)
		}
		if left != nil {
			w.loseAbandoned(left.Sector, left.Name)
		}
		return
	}
	var pl *Planet
	switch {
	case i >= 0:
		pl = e.Planets[i]
	case left != nil:
		pl = left // still its own: the display updates the record
	default:
		e.Planets = append(e.Planets, &Planet{Made: dayKey(w)})
		pl = e.Planets[len(e.Planets)-1]
	}
	// A display with citadel lines is the truth (no level line while
	// the first is under construction: level 0); one without them (an
	// action's redisplay, cut short) leaves the projection standing.
	*pl = w.Now(pl)
	pl.Number, pl.Sector, pl.Name, pl.Class, pl.Seen = p.Number, p.Sector, p.Name, p.Class, dayKey(w)
	if p.Owner != "" {
		pl.Corp = 0
		if p.OwnerCorp != nil {
			pl.Corp = *p.OwnerCorp
		}
	}
	if p.Citadel != nil || p.BuildDays != nil {
		pl.Citadel, pl.Building, pl.BuildDays = 0, p.Building, 0
		if p.Citadel != nil {
			pl.Citadel = *p.Citadel
		}
		if p.BuildDays != nil {
			pl.BuildDays = *p.BuildDays
		}
	}
	if p.Treasury != nil {
		if pl.Treasury >= robbedFrom && *p.Treasury < pl.Treasury/2 {
			// Half of it gone that the rival didn't take: someone landed
			// while it was away (below level 2 anyone may), and will
			// again (goals.safeLevel). The game says nothing of it.
			pl.Robbed = dayKey(w)
			w.intrude(pl.Sector, "")
		}
		pl.Treasury = *p.Treasury
	}
	for _, it := range p.Products {
		if g := slices.Index(Products, it.Product); g >= 0 {
			pl.Amount[g], pl.Daily[g] = it.Amount, it.Daily
			if it.Colonists != nil {
				pl.Colonists[g] = *it.Colonists
			}
		}
	}
	if p.Fighters != nil {
		pl.Fighters = p.Fighters.Amount
	}
	if p.MilitaryReaction != nil {
		pl.Military = *p.MilitaryReaction
	}
	if p.QCannonAtmos != nil && p.QCannonSector != nil {
		pl.Armed, pl.Atmos, pl.SectLvl = true, *p.QCannonAtmos, *p.QCannonSector
	}
	if p.PlanetShields != nil {
		pl.Shields = *p.PlanetShields
	}
	e.landed = pl
}

// ownCorp: corp (a planet's owning corporation) is the trader's own.
func (w *World) ownCorp(corp *int) bool {
	return corp != nil && w.Status.Corp != nil && *corp == *w.Status.Corp
}

// Landed is the rival's planet it is on now, or nil.
func (w *World) Landed() *Planet { return w.Estate.landed }

// Age of a planet's display in days.
func (w *World) planetAge(p *Planet) int {
	if p.Seen == "" {
		return 0
	}
	return max(0, w.Age(p.Seen))
}

// Now is the planet as it should be today, projected from its last
// display: products grow by the day's production, the treasury by its
// 4% a night, and a build counts down (and adds a level when done).
// Only the rival's own numbers, so fog of war holds.
func (w *World) Now(p *Planet) Planet {
	n := *p
	d := w.planetAge(p)
	if d == 0 {
		return n
	}
	for g := range n.Amount {
		n.Amount[g] += n.Daily[g] * d
	}
	n.Treasury = int64(float64(n.Treasury) * math.Pow(1+TreasuryRate, float64(d)))
	if n.BuildDays > 0 {
		n.BuildDays = max(0, n.BuildDays-d)
		if n.BuildDays == 0 {
			n.Citadel++ // the level it was building is done
			n.Building = ""
		}
	}
	return n
}

// TreasuryRate is a citadel treasury's nightly interest (measured: 4%).
const TreasuryRate = 0.04

// Treasuries is the credits the rival believes are in its citadels now.
func (w *World) Treasuries() int64 {
	var t int64
	for _, p := range w.Estate.Planets {
		t += w.Now(p).Treasury
	}
	return t
}

// Population is a planet's colonists in thousands.
func (p Planet) Population() int { return p.Colonists[0] + p.Colonists[1] + p.Colonists[2] }
