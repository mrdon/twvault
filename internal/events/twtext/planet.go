package twtext

import (
	"regexp"
	"strings"

	"github.com/mrdon/twvault/internal/events"
)

var (
	// "Planet #3 in sector 1000: Home"
	planetHeadRe = regexp.MustCompile(`^Planet #(\d+) in sector (\d+): (.+)$`)
	// "Class M, Earth Type"
	planetClassRe = regexp.MustCompile(`^Class (\w+), (.+)$`)
	// "Fuel Ore       0          0          0          0": colonists
	// (n/a for fighters), daily product, on the planet, on the ship.
	planetRowRe = regexp.MustCompile(`^(Fuel Ore|Organics|Equipment|Fighters)\s+(n/a|[\d,]+)\s+([\d,]+)\s+([\d,]+)\s+([\d,]+)$`)
)

// ParsePlanet returns the planet display in text, or nil.
func ParsePlanet(text string) *events.PlanetInfo {
	var p *events.PlanetInfo
	ls := lines(text)
	for i, l := range ls {
		l = strings.TrimSpace(l)
		if m := planetHeadRe.FindStringSubmatch(l); m != nil {
			p = &events.PlanetInfo{Name: m[3], Products: []events.PlanetItem{}}
			p.Source = events.SourceText
			p.Number, _ = atoi(m[1])
			p.Sector, _ = atoi(m[2])
			continue
		}
		if p == nil {
			continue
		}
		if m := planetClassRe.FindStringSubmatch(l); m != nil && p.Class == "" {
			p.Class, p.ClassName = m[1], m[2]
		} else if v, ok := strings.CutPrefix(l, "Created by: "); ok {
			p.CreatedBy = v
		} else if v, ok := strings.CutPrefix(l, "Claimed by: "); ok {
			p.Owner = v
		} else if m := planetRowRe.FindStringSubmatch(l); m != nil {
			it := events.PlanetItem{}
			it.Daily, _ = atoi(m[3])
			it.Amount, _ = atoi(m[4])
			it.OnBoard, _ = atoi(m[5])
			if m[1] == "Fighters" {
				p.Fighters = &it
				planetCitadel(p, ls[i+1:]) // the lines under the table
				return p
			}
			it.Product = productName(m[1])
			if n, ok := atoi(m[2]); ok {
				it.Colonists = &n
			}
			p.Products = append(p.Products, it)
		}
	}
	if p == nil || p.Fighters == nil {
		return nil // cut short: not a whole display
	}
	return p
}

var (
	nameRe     = regexp.MustCompile(`What do you want to name this planet\?`)
	builtRe    = regexp.MustCompile(`^For building this planet you receive`)
	claimRe    = regexp.MustCompile(`^<Claim Ownership of this Planet>`)
	terraRe    = regexp.MustCompile(`<Land on (.+)>`)
	planetOpRe = regexp.MustCompile(`^How many (?:(Fighters)|groups of (Colonists)|holds of (.+?)) do you want to (leave|take)\b`)
	// What the game says when the transfer went through.
	planetDoneRe = regexp.MustCompile(`^Done!|^The Colonists disembark|^The Colonists file aboard your ship|^You load the |^You unload the |^The Fighters join your battle force`)
	// <Take all>: "You took 30 holds of equipment."
	tookRe = regexp.MustCompile(`^You took ([\d,]+) holds of (.+)\.$`)
)

// planetNotices returns what the player did to a planet in t.
func (d *Decoder) planetNotices(t *events.Turn, prev *events.Turn) []*events.Notice {
	var out []*events.Notice
	if _, m := findLine(t.Text, terraRe); m != nil {
		d.landed = m[1]
	}
	name, sector := d.landed, sectorOf(d.sector)
	if p := d.planet; p != nil {
		name, sector = p.Name, events.Ptr(p.Sector)
	}
	if l, m := findLine(t.Text, builtRe); m != nil && prev != nil && nameRe.MatchString(prev.Text) {
		n := notice("planet_created", l)
		n.Planet, n.Sector = strings.TrimSpace(strings.TrimRight(t.Keys, "\r")), sectorOf(d.sector)
		out = append(out, n)
	}
	if l, m := findLine(t.Text, claimRe); m != nil && strings.Contains(t.Text, "Done!") {
		n := notice("planet_claimed", l)
		n.Planet, n.Sector = name, sector
		out = append(out, n)
	}
	for _, l := range lines(t.Text) {
		if m := tookRe.FindStringSubmatch(strings.TrimSpace(l)); m != nil {
			n := notice("planet_take", strings.TrimSpace(l))
			c, _ := atoi(m[1])
			n.Count, n.Product, n.Planet, n.Sector = &c, productName(m[2]), name, sector
			out = append(out, n)
		}
	}
	if m := promptMatch(prev, planetOpRe); m != nil {
		l, done := findLine(t.Text, planetDoneRe)
		count, ok := answer(prev, t.Keys)
		if done != nil && ok && count > 0 {
			n := notice("planet_"+m[4], l)
			n.Count, n.Planet, n.Sector = &count, name, sector
			switch {
			case m[1] != "":
				n.Product = "fighters"
			case m[2] != "":
				n.Product = "colonists"
			default:
				n.Product = productName(m[3])
			}
			out = append(out, n)
		}
	}
	return out
}
