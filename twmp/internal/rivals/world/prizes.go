package world

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"github.com/mrdon/twvault/internal/events"
)

// A raider's knowledge of other traders' planets (goals/plunder.go):
// only what it was shown. A sector display names a planet and marks it
// shielded, never its owner or defences; landing shows the rest (the
// owner, citadel, treasury, fighters), and a planet's fighters stopping
// the landing show how many there are. Nothing is read from the game's
// files, so fog of war holds.

// Prize is another trader's planet, as the rival last saw it.
type Prize struct {
	Sector   int    `json:"sector"`
	Name     string `json:"name"`
	Number   int    `json:"number,omitempty"`
	Owner    string `json:"owner,omitempty"`
	Citadel  int    `json:"citadel,omitempty"`
	Fighters int    `json:"fighters,omitempty"` // on the planet, as its encounter or display showed
	Shields  int    `json:"shields,omitempty"`  // planetary shields, as its encounter showed
	Shielded bool   `json:"shielded,omitempty"` // the sector display marks it so
	Treasury int64  `json:"treasury,omitempty"`
	Seen     string `json:"seen,omitempty"`  // the day its defences were last seen
	Tried    string `json:"tried,omitempty"` // the day the rival last tried to land on it
	// Known: the rival has seen its defences (landed, or stopped by
	// them); before that a raider only knows it is there.
	Known bool `json:"known,omitempty"`
	// BuildDays is the days left on the citadel level under
	// construction, as its display showed them on Seen; 0 for none.
	BuildDays int `json:"build_days,omitempty"`
	// Its quasar cannon, as its display showed it on Seen (Fuel the
	// planet's fuel ore, its power × 100; the levels in percent) and as
	// it fired on the rival: Blast is the most fighters one shot took,
	// Deadly that one destroyed the ship. Military is the display's
	// military reaction.
	Cannon   bool `json:"cannon,omitempty"`
	Fuel     int  `json:"fuel,omitempty"`
	Atmos    int  `json:"atmos,omitempty"`
	SectLvl  int  `json:"sect_lvl,omitempty"`
	Military int  `json:"military,omitempty"`
	Blast    int  `json:"blast,omitempty"`
	Deadly   bool `json:"deadly,omitempty"`
	// Looked is the day its citadel, fighters and cannon were last
	// shown: landing on it (its display, with the cannon's fuel ore) or
	// a planet scanner's list before landing (the cannon's atmospheric
	// level, not its fuel ore). Shown before landing, nothing else is:
	// not its treasury, so Seen stays.
	Looked string `json:"looked,omitempty"`
}

// Plunder is what raiding planets has brought the rival, ever.
type Plunder struct {
	Invaded int   `json:"invaded,omitempty"` // planets whose fighters it destroyed to land
	Claimed int   `json:"claimed,omitempty"` // others' planets it claimed
	Stolen  int64 `json:"stolen,omitempty"`  // credits taken from others' treasuries
	// Blasted is the fighters others' quasar cannons took from it, and
	// Killed the ships they destroyed.
	Blasted int `json:"blasted,omitempty"`
	Killed  int `json:"killed,omitempty"`
}

// Prizes lists the other traders' planets the rival knows of: those it
// has landed on or been stopped by, and those in the sector displays
// it remembers that are not its own. Not Terra, nor any in Federation
// space, nor Ferrengal (notPrize). In a fixed order: by sector, then name.
func (w *World) Prizes() []*Prize {
	e := &w.Estate
	byKey := map[string]*Prize{}
	for _, p := range e.Prizes {
		byKey[prizeKey(p.Sector, p.Name)] = p
	}
	// Planets seen from afar count too: a probe's route or a holo scan
	// shows a sector's planets as its display does.
	for _, s := range sortedKeys(w.Sectors) {
		v := w.Sectors[s]
		if v == nil || w.FedSpace(s) {
			continue
		}
		e.addPrizes(w, byKey, s, v.Planets)
	}
	for _, s := range sortedKeys(w.Scanned) {
		if v := w.Scanned[s]; v != nil && w.Sectors[s] == nil && !w.FedSpace(s) {
			e.addPrizes(w, byKey, s, v.Planets)
		}
	}
	out := slices.Clone(e.Prizes)
	slices.SortFunc(out, func(a, b *Prize) int {
		if a.Sector != b.Sector {
			return a.Sector - b.Sector
		}
		return strings.Compare(a.Name, b.Name)
	})
	return slices.DeleteFunc(out, func(p *Prize) bool {
		return w.ownPlanet(p.Sector, p.Name) || w.FedSpace(p.Sector) || notPrize(p.Name)
	})
}

// notPrize says whether a planet is never a trader's to raid: Terra,
// and Ferrengal, the Ferrengi's home (986 in the seasons' universe),
// which shows as an unowned planet with no fighters: in seasons
// warlords raided it and lost their ships.
func notPrize(name string) bool {
	return strings.EqualFold(name, "Terra") || strings.EqualFold(name, "Ferrengal")
}

func prizeKey(sector int, name string) string { return name + "@" + strconv.Itoa(sector) }

// ownPlanet says whether the rival's estate holds a planet by that
// name in that sector, abandoned (found.go) or not: it is still its own.
func (w *World) ownPlanet(sector int, name string) bool {
	is := func(p *Planet) bool { return p.Sector == sector && p.Name == name }
	return slices.ContainsFunc(w.Estate.Planets, is) || slices.ContainsFunc(w.Estate.Abandoned, is)
}

// Owns says whether the planet by that name in that sector is one of
// the rival's.
func (w *World) Owns(sector int, name string) bool { return w.ownPlanet(sector, name) }

// prize finds (or starts) the record of the planet in a sector by name.
func (w *World) prize(sector int, name string) *Prize {
	e := &w.Estate
	for _, p := range e.Prizes {
		if p.Sector == sector && p.Name == name {
			return p
		}
	}
	p := &Prize{Sector: sector, Name: name}
	e.Prizes = append(e.Prizes, p)
	return p
}

// OnPrize is the other trader's planet the rival is on now, or nil.
func (w *World) OnPrize() *Prize { return w.Estate.onPrize }

// applyPrizes folds in what the rival saw of others' planets.
func (w *World) applyPrizes(typ string, line []byte) {
	e := &w.Estate
	switch typ {
	case events.TypePlanet:
		var p events.PlanetInfo
		if json.Unmarshal(line, &p) != nil {
			break
		}
		e.onPrize = nil
		if p.Owner == "" || p.Owner == w.Status.Trader || w.Status.Trader == "" || p.Name == "" {
			break
		}
		pr := w.prize(p.Sector, p.Name)
		pr.Number, pr.Owner, pr.Seen, pr.Known, pr.Looked = p.Number, p.Owner, dayKey(w), true, dayKey(w)
		pr.Citadel, pr.Treasury, pr.BuildDays = 0, 0, 0
		if p.Citadel != nil {
			pr.Citadel = *p.Citadel
		}
		if p.BuildDays != nil {
			pr.BuildDays = *p.BuildDays
		}
		if p.Treasury != nil {
			pr.Treasury = *p.Treasury
		}
		if p.Fighters != nil {
			pr.Fighters = p.Fighters.Amount
		}
		if p.PlanetShields != nil {
			pr.Shields = *p.PlanetShields
		}
		pr.Military = 0
		if p.MilitaryReaction != nil {
			pr.Military = *p.MilitaryReaction
		}
		if p.QCannonPower != nil && p.QCannonAtmos != nil && p.QCannonSector != nil {
			// 1.03d: the power is the fuel ore / 100 (docs/events.md).
			pr.Cannon, pr.Fuel, pr.Atmos, pr.SectLvl = true, *p.QCannonPower*100, *p.QCannonAtmos, *p.QCannonSector
		} else if pr.Citadel < 3 {
			// No cannon: a blast in its sector was another planet's.
			pr.Cannon, pr.Blast, pr.Deadly, pr.Fuel = false, 0, false, 0
		}
		e.onPrize = pr
	case events.TypePlanetScan:
		var s events.PlanetScan
		if json.Unmarshal(line, &s) == nil && s.Sector != nil {
			w.scannedPrizes(*s.Sector, s.Planets)
		}
	case events.TypeSector:
		var v events.Sector
		if e.blast != nil && json.Unmarshal(line, &v) == nil && v.Sector == e.blast.sector {
			e.markBlast(w, *e.blast, v.Planets)
			e.blast = nil
		}
	case events.TypeEncounter:
		var en events.Encounter
		if json.Unmarshal(line, &en) != nil || en.Kind != "planet" {
			break
		}
		sector := w.Here
		if en.Sector != nil {
			sector = *en.Sector
		}
		name := en.Planet
		if v := w.Sectors[sector]; name == "" && v != nil && len(v.Planets) == 1 {
			name = v.Planets[0].Name
		}
		if name == "" {
			break
		}
		pr := w.prize(sector, name)
		pr.Seen, pr.Known = dayKey(w), true
		if en.Fighters != nil {
			pr.Fighters = *en.Fighters
		}
		if en.Shields != nil {
			pr.Shields = *en.Shields
		} else {
			pr.Shields = 0 // the shields are down: the fighters are what is left
		}
	case events.TypeCombat:
		var c events.Combat
		if json.Unmarshal(line, &c) != nil || c.Planet == "" {
			break
		}
		if pr := w.prize(w.Here, c.Planet); c.EnemyLeft != nil {
			pr.Fighters = *c.EnemyLeft
		} else if c.EnemyShields != nil {
			pr.Shields = *c.EnemyShields
		}
	case events.TypeTreasury:
		var t events.Treasury
		if json.Unmarshal(line, &t) != nil || e.onPrize == nil {
			break
		}
		if t.Action == "withdraw" && t.Amount != nil {
			e.Plunder.Stolen += *t.Amount
		}
		if t.Balance != nil {
			e.onPrize.Treasury = *t.Balance
		}
	case events.TypeNotice:
		var n events.Notice
		if json.Unmarshal(line, &n) != nil {
			break
		}
		switch n.Kind {
		case "quasar_blast":
			w.blasted(&n)
		case "invaded_planet":
			e.Plunder.Invaded++
			if n.Sector != nil && n.Planet != "" {
				pr := w.prize(*n.Sector, n.Planet)
				pr.Fighters, pr.Shields = 0, 0
			}
		case "planet_claimed":
			if pr := e.onPrize; pr != nil {
				// Its own now: the estate takes it from the prize's
				// display (owner and all the rest follow on the next).
				e.Plunder.Claimed++
				e.Planets = append(e.Planets, &Planet{Number: pr.Number, Sector: pr.Sector, Name: pr.Name,
					Citadel: pr.Citadel, Treasury: pr.Treasury, Fighters: pr.Fighters, BuildDays: pr.BuildDays,
					Seen: dayKey(w), Made: dayKey(w), Taken: true})
				e.landed = e.Planets[len(e.Planets)-1]
				e.Prizes = slices.DeleteFunc(e.Prizes, func(p *Prize) bool { return p == pr })
				e.onPrize = nil
			}
		}
	case events.TypeDone:
		var d events.Done
		if json.Unmarshal(line, &d) == nil && (d.Action == "liftoff" || d.Action == "move") {
			e.onPrize = nil
		}
	}
}

// scannedPrizes folds in a planet scanner's list of the planets in
// sector s: the citadel, fighters, reaction and the cannon's landing
// level, of each that is not the rival's own. A shielded planet shows
// none of it, but only level 5 shows shields: a cannon, at its worst.
func (w *World) scannedPrizes(s int, planets []events.ScanPlanet) {
	for _, p := range planets {
		if p.Name == "" || notPrize(p.Name) || w.ownPlanet(s, p.Name) || p.Owner != "" && p.Owner == w.Status.Trader {
			continue
		}
		pr := w.prize(s, p.Name)
		pr.Number, pr.Known, pr.Looked = p.Number, true, dayKey(w)
		if p.Shielded {
			pr.Shielded, pr.Citadel, pr.Cannon, pr.Atmos = true, max(pr.Citadel, 5), true, 100
			continue
		}
		if p.Citadel != pr.Citadel {
			pr.BuildDays = 0 // a level since its display: what it builds now isn't shown
		}
		pr.Owner, pr.Citadel, pr.Fighters, pr.Military = p.Owner, p.Citadel, p.Fighters, p.MilitaryReaction
		pr.Cannon, pr.Atmos = p.QCannonAtmos != nil, 0
		if p.QCannonAtmos != nil {
			pr.Atmos = *p.QCannonAtmos
		} else {
			// No cannon: a blast in its sector was another planet's.
			pr.Blast, pr.Deadly, pr.Fuel = 0, false, 0
		}
	}
}

// addPrizes adds the planets shown in sector s that the rival doesn't
// know of yet, and refreshes the shield mark of those it does.
func (e *Estate) addPrizes(w *World, byKey map[string]*Prize, s int, planets []events.Planet) {
	for _, pl := range planets {
		k := prizeKey(s, pl.Name)
		if p := byKey[k]; p != nil {
			p.Shielded = pl.Shielded
			continue
		}
		if pl.Name == "" || notPrize(pl.Name) || w.ownPlanet(s, pl.Name) {
			continue
		}
		p := &Prize{Sector: s, Name: pl.Name, Shielded: pl.Shielded}
		e.Prizes = append(e.Prizes, p)
		byKey[k] = p
	}
}

// blasted records a planet's quasar cannon firing on the rival: as it
// entered the planet's sector or landed (docs/events.md). The planets
// in that sector that aren't its own all get the mark; it seldom
// matters which, as a sector rarely has two. A blast that names no
// fighters destroyed the ship.
func (w *World) blasted(n *events.Notice) {
	e := &w.Estate
	took := w.Fighters() + w.Shields()
	if n.Count != nil {
		took = *n.Count
		e.Plunder.Blasted += took
	} else {
		e.Plunder.Killed++
	}
	if n.Sector == nil {
		return
	}
	b := blast{sector: *n.Sector, took: took, deadly: n.Count == nil}
	v := w.Sectors[*n.Sector]
	if v == nil {
		// Entering a sector not seen before, the blast comes before
		// its display: marked when the display comes.
		e.blast = &b
		return
	}
	e.markBlast(w, b, v.Planets)
}

// blast is a quasar cannon's shot at the rival, waiting for its
// sector's display.
type blast struct {
	sector, took int
	deadly       bool
}

// markBlast marks the others' planets in the blast's sector.
func (e *Estate) markBlast(w *World, b blast, planets []events.Planet) {
	for _, pl := range planets {
		if pl.Name == "" || notPrize(pl.Name) || w.ownPlanet(b.sector, pl.Name) {
			continue
		}
		pr := w.prize(b.sector, pl.Name)
		pr.Cannon, pr.Blast = true, max(pr.Blast, b.took)
		if b.deadly {
			pr.Deadly = true
		}
	}
}

// gonePrizes forgets the prizes in a sector its display no longer
// lists: busted (a trader buying experience leaves "Dust" planets
// behind) or destroyed. Raiding one would spend the trip on nothing.
func (w *World) gonePrizes(v *events.SectorView) {
	w.Estate.Prizes = slices.DeleteFunc(w.Estate.Prizes, func(p *Prize) bool {
		return p.Sector == v.Sector && !slices.ContainsFunc(v.Planets, func(pl events.Planet) bool { return pl.Name == p.Name })
	})
}
