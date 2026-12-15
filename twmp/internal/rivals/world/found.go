package world

import (
	"encoding/json"
	"slices"
	"strings"

	"github.com/mrdon/twvault/internal/events"
)

// A base that someone has found. In QA a player found a rival's planet
// and the rival kept building it and banking on it. A planet's position is
// its only defence until level 2, so once someone knows where it is, the
// rival stops investing in it (goals/abandon.go). The evidence is only
// what the game showed the rival (fog of war):
//
//   - its planet showed another owner when it landed, or the planet's
//     fighters stopped it (someone claimed it);
//   - its mail told of an attack on the planet (planet_invaded,
//     fighters_destroyed, shields_destroyed, fighters_lost with planet);
//   - its mail told of a trader in the planet's sector: fighters there
//     destroyed or lost attacking (fighters_destroyed, fighters_lost
//     with sector), mines there detonated (mines_detonated), or its
//     fighters there reporting a ship that entered (entered_sector);
//   - its treasury showed money gone that it did not take (Robbed).
//
// The Ferrengi wander everywhere, and a hit by them says no trader knows
// the sector, so it is not counted.

// intrude notes a sign that another trader was in sector s, which holds
// one of the rival's planets, today.
func (w *World) intrude(s int, who string) {
	if s <= 0 || who == w.Status.Trader && who != "" || strings.HasPrefix(strings.ToLower(who), "ferreng") {
		return
	}
	e := &w.Estate
	if e.Intruded == nil {
		e.Intruded = map[int]*Raid{}
	}
	e.Intruded[s] = &Raid{Who: who, Date: dayKey(w)}
}

// applyFound records the found signs among the notices, and drops an
// abandoned planet that a scan or an encounter shows is someone else's
// now. It runs before applyPrizes, so that the planet becomes a prize.
func (w *World) applyFound(typ string, line []byte) {
	e := &w.Estate
	switch typ {
	case events.TypeNotice:
		var n events.Notice
		if json.Unmarshal(line, &n) != nil {
			return
		}
		switch n.Kind {
		case "planet_invaded", "fighters_destroyed", "shields_destroyed", "fighters_lost", "mines_detonated", "entered_sector":
		default:
			return
		}
		if n.Planet != "" {
			if i := slices.IndexFunc(e.Planets, func(p *Planet) bool { return p.Name == n.Planet }); i >= 0 {
				w.intrude(e.Planets[i].Sector, n.Who)
			}
			return
		}
		if n.Sector != nil && w.HasPlanetIn(*n.Sector) && (n.Kind != "fighters_destroyed" || n.Who != "") {
			w.intrude(*n.Sector, n.Who)
		}
	case events.TypePlanetScan:
		var s events.PlanetScan
		if json.Unmarshal(line, &s) != nil || s.Sector == nil {
			return
		}
		for _, p := range s.Planets {
			if p.Owner != "" && p.Owner != w.Status.Trader {
				w.loseAbandoned(*s.Sector, p.Name)
			}
		}
	case events.TypeEncounter:
		// Its planet's fighters never stop their owner: an abandoned
		// planet whose fighters stop the rival is someone else's.
		var en events.Encounter
		if json.Unmarshal(line, &en) != nil || en.Kind != "planet" {
			return
		}
		s := w.Here
		if en.Sector != nil {
			s = *en.Sector
		}
		name := en.Planet
		if v := w.Sectors[s]; name == "" && v != nil && len(v.Planets) == 1 {
			name = v.Planets[0].Name
		}
		w.loseAbandoned(s, name)
	}
}

// loseAbandoned forgets an abandoned planet that someone else owns now:
// it is Lost, and is the same as any other trader's planet to a raider.
func (w *World) loseAbandoned(s int, name string) {
	e := &w.Estate
	i := slices.IndexFunc(e.Abandoned, func(p *Planet) bool { return p.Sector == s && p.Name == name })
	if i < 0 {
		return
	}
	if e.Abandoned[i] == e.landed {
		e.landed = nil
	}
	e.Lost = append(e.Lost, name)
	e.Abandoned = slices.Delete(e.Abandoned, i, i+1)
}

// Found is who the rival has evidence found planet pl, and whether it
// has any: a sign in its sector since the planet was made or claimed
// ("" Made, from before the field existed, takes any sign). who is ""
// when the game did not name anyone (a treasury robbed).
func (w *World) Found(pl *Planet) (string, bool) {
	r := w.Estate.Intruded[pl.Sector]
	if r == nil || r.Date < pl.Made {
		return "", false
	}
	return r.Who, true
}

// Abandon moves one of the rival's planets out of its estate. It is
// still the rival's (in the game, and for the wins, which count what
// each trader owns), but it gets no more colonists, products, money or
// fighters. A planet with something on it worth taking is stripped
// (goals/abandon.go: Strip) while it is still the rival's.
func (w *World) Abandon(pl *Planet, why string) {
	e := &w.Estate
	i := slices.Index(e.Planets, pl)
	if i < 0 {
		return
	}
	e.Planets = slices.Delete(e.Planets, i, i+1)
	*pl = w.Now(pl)
	if pl.Seen != "" {
		pl.Seen = dayKey(w) // the projection is folded in
	}
	pl.Left, pl.Why = dayKey(w), why
	pl.Strip = pl.Number > 0 && (pl.Population() > 0 || pl.Treasury > 0)
	e.Abandoned = append(e.Abandoned, pl)
}

// Burned says whether sector s is within hops of a base the rival
// abandoned, or a sector where it found signs of another trader at one
// of its planets: a new base goes elsewhere (goals/site.go).
func (w *World) Burned(s, hops int) bool {
	var near []int
	for _, p := range w.Estate.Abandoned {
		near = append(near, p.Sector)
	}
	for _, x := range sortedKeys(w.Estate.Intruded) {
		near = append(near, x)
	}
	if len(near) == 0 {
		return false
	}
	dist := map[int]int{s: 0}
	queue := []int{s}
	for len(queue) > 0 {
		x := queue[0]
		queue = queue[1:]
		if slices.Contains(near, x) {
			return true
		}
		if dist[x] == hops {
			continue
		}
		for _, n := range w.Neighbours(x) {
			if _, ok := dist[n]; !ok {
				dist[n] = dist[x] + 1
				queue = append(queue, n)
			}
		}
	}
	return false
}

// AbandonedPrize is the prize record a raider's visit to its abandoned
// planet pl goes by (goals/abandon.go: Revisit): the record the planet's
// encounter and display update, as for any planet it raids. Prizes
// leaves it out while pl is still the rival's.
func (w *World) AbandonedPrize(pl *Planet) *Prize {
	pr := w.prize(pl.Sector, pl.Name)
	if pr.Number == 0 {
		pr.Number = pl.Number
	}
	return pr
}

// abandonedAt is the index of the abandoned planet displayed as p, or
// -1.
func (e *Estate) abandonedAt(p *events.PlanetInfo) int {
	return slices.IndexFunc(e.Abandoned, func(x *Planet) bool {
		return p.Number > 0 && x.Number == p.Number || x.Sector == p.Sector && x.Name == p.Name
	})
}
