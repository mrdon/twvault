package twtext

import (
	"regexp"
	"strings"

	"github.com/mrdon/twvault/internal/events"
)

func init() {
	events.RegisterDefault(func(events.Session) events.Decoder { return &Decoder{} })
}

// Decoder makes L2 events from turn text alone. It is the decoder for
// versions without their own, and version decoders embed it.
type Decoder struct {
	sector *events.Sector // the last sector displayed
	port   *events.Port   // the last port report
	trades Trades
	list   *navList // a navigation list being gathered (nav.go)

	// What the turns before showed, for the ones that answer them.
	prev      *events.Turn       // the previous turn
	credits   *int64             // the player's credits, as last shown
	attack    *events.Confirm    // the attack under way
	planet    *events.PlanetInfo // the planet landed on, once displayed
	landed    string             // the planet landed on, by name (Terra)
	naming    string             // a new planet's name, typed, until it is made
	hops      *int               // the hops of a planetary TransWarp asked about
	scanner   string             // the scanner chosen at the Emporium
	holds     int                // holds a class 0 port priced
	deploying *events.Deploy     // a deploy asked for, not yet done
	wanted    string             // the trader a reward is being posted on
	hit       string             // the trader an Underground contract is being placed on
	standoff  *events.Encounter  // the fighters stopping the ship
	hail      *events.Encounter  // the ship hailing the player's
	landing   string             // the planet being landed on, by name, until back in space
	claim     string             // the trader a reward is being claimed for
	// shipClasses names the Shipyards' ship numbers, from their lists.
	shipClasses map[int]string
	journal     journal  // the Daily Journal, across its pages
	ranks       rankings // the trader rankings, across their pages
}

// File ignores file I/O.
func (d *Decoder) File(events.FileOp) {}

// Turn parses the turn's text.
func (d *Decoder) Turn(t *events.Turn) []events.Semantic {
	var out []events.Semantic
	prev, credits, before := d.prev, d.credits, d.sector
	d.prev = t
	sectors := ParseSectors(t.Text)
	for _, s := range sectors {
		d.sector = s
		out = append(out, s)
	}
	out = append(out, d.nav(t)...)
	out = append(out, cimWarps(t)...)
	if c := ParseCourse(t.Text); c != nil {
		out = append(out, c)
	}
	if s := d.shipyard(t); s != nil {
		out = append(out, s)
	}
	if s := d.scan(t, prev); s != nil {
		out = append(out, s)
	}
	if s := ParsePlanetScan(t.Text); s != nil {
		s.Sector = sectorOf(d.sector)
		out = append(out, s)
	}
	if p := ParsePlanet(t.Text); p != nil {
		d.planet = p
		out = append(out, p)
	}
	if p := ParsePort(t.Text); p != nil {
		d.portSector(p, t)
		// The sector typed at "What sector is the port in? [569]" (or
		// its default): the screen may not have it.
		if p.Sector == nil && promptMatch(prev, portAskRe) != nil {
			if n, ok := answer(prev, t.Keys); ok {
				p.Sector = &n
			}
		}
		d.port = p
		out = append(out, p)
	}
	for _, tr := range d.trades.Turn(t.Keys, t.Text) {
		if p := d.port; p != nil && p.Name == tr.Port {
			tr.Sector = p.Sector
		}
		out = append(out, tr)
	}
	if s := ParseStatus(t.Text); s != nil {
		out = append(out, s)
	}
	for _, m := range ParseMessages(t.Text) {
		out = append(out, m)
	}
	shooter := ""   // who attacked the ship this turn
	destroyed := "" // whose ship the player destroyed this turn
	notices := ParseNotices(t.Text)
	var wreck *int // where the player's ship was destroyed this turn
	for _, n := range notices {
		if n.Kind == "ship_destroyed" && n.Sector != nil {
			wreck = n.Sector
		}
	}
	for _, n := range notices {
		switch n.Kind {
		case "destroyed_ship":
			if a := d.attack; n.Who == "" && a != nil && a.Action == "attack_ship" {
				// An alien's spoils don't name it ("For eliminating
				// this do-gooder"): it is the ship attacked.
				n.Who = a.Who
			}
			destroyed = n.Who
		case "left_sector":
			// "An Escape Pod warps out of this sector!" just after
			// destroying a ship is its owner's.
			if n.Who == "An Escape Pod" && destroyed != "" {
				n.Who = destroyed
			}
		case "attacked":
			if s := entering(t, prev, n); s != nil {
				n.Sector = s
			}
			attacker(n, sectors, before)
			if n.Sector == nil {
				n.Sector = sectorOf(before)
			}
			shooter = n.Who
		case "ship_destroyed":
			if n.Who == "" {
				n.Who = shooter // a port that fired back
			}
			if n.Sector == nil {
				n.Sector = entering(t, prev, n)
			}
		case "mine_hit":
			if n.Sector == nil && wreck != nil {
				n.Sector = wreck // the mines destroyed the ship: not where the pod went
			}
			if n.Sector == nil {
				n.Sector = entering(t, prev, n)
			}
			if n.Sector == nil && len(sectors) > 0 {
				n.Sector = events.Ptr(sectors[0].Sector)
			}
		case "port_destroyed":
			if s := before; s != nil && s.Port != nil {
				n.Who, n.Sector = s.Port.Name, events.Ptr(s.Sector)
			}
		case "planet_destroyed":
			// Landed there: the sector shown before, the planet last
			// displayed.
			n.Sector = sectorOf(before)
			if d.planet != nil {
				n.Planet, n.Number = d.planet.Name, d.planetNumber()
			}
		case "invaded_planet":
			// The planet's display follows in the same turn.
			n.Sector = sectorOf(before)
			if d.planet != nil {
				n.Planet, n.Number, n.Sector = d.planet.Name, d.planetNumber(), events.Ptr(d.planet.Sector)
			} else if g := d.guarded(); g != nil {
				n.Planet = g.Planet
			}
		case "quasar_blast":
			// Fired as the ship enters a sector (an autopilot's last
			// "Auto Warping to sector 500", the display after the
			// pause) or lands, where the ship is.
			n.Sector = sectorOf(before)
			if s := entering(t, prev, n); s != nil {
				n.Sector = s
			} else if len(sectors) > 0 {
				n.Sector = events.Ptr(sectors[len(sectors)-1].Sector)
			} else if s, ok := movedTo(prev, t); ok {
				// A move next door (M, the sector typed): the blast
				// comes before the new sector's display.
				n.Sector = &s
			}
		case "retreated", "fed_attacked":
			// The sector shown before: the fighters held it, or were
			// deployed there.
			n.Sector = sectorOf(before)
		}
		out = append(out, n)
	}
	for _, n := range d.planetNotices(t, prev) {
		out = append(out, n)
	}
	out = append(out, d.citadel(t, prev)...)
	for _, n := range d.evicted(t) {
		out = append(out, n)
	}
	for _, n := range d.crimes(t, prev) {
		out = append(out, n)
	}
	if b := d.buy(t, prev, credits); b != nil {
		out = append(out, b)
	}
	if dep := d.deploy(t, prev); dep != nil {
		out = append(out, dep)
	}
	if c := d.combat(t, prev); c != nil {
		out = append(out, c)
	}
	if c := d.confirm(t, prev); c != nil {
		out = append(out, c)
	}
	e, paid := d.encounter(t, prev)
	if paid != nil {
		out = append(out, paid)
	}
	if e != nil {
		out = append(out, e)
	}
	if n := d.reward(t); n != nil {
		out = append(out, n)
	}
	for _, n := range d.journal.turn(t.Text) {
		out = append(out, n)
	}
	if r := d.ranks.turn(t.Text); r != nil {
		out = append(out, r)
	}
	if g := ParseGame(t.Text); g != nil {
		out = append(out, g)
	}
	for _, b := range ParseBank(t.Text) {
		out = append(out, b)
	}
	if c := lastCredits(t.Text); c != nil {
		d.credits = c
	}
	if t.Prompt.Kind == events.PromptCommand {
		// Back in space: off any planet, the attack over.
		d.planet, d.landed, d.attack, d.standoff, d.hail = nil, "", nil, nil, nil
		if !strings.EqualFold(strings.TrimSpace(t.Keys), "l") {
			d.landing = ""
		}
	}
	if t.Prompt.Kind == events.PromptPlanet && d.guarded() != nil {
		// Landed: the planet's fighters are beaten.
		d.attack, d.standoff = nil, nil
	}
	return out
}

// attacker fills in an attack's sector, and who owns the fighters that
// attacked, from the sector display shown with it (or, when the attack
// destroyed them, the one shown before): fighters there that are not
// the player's.
func attacker(n *events.Notice, sectors []*events.Sector, before *events.Sector) {
	if before != nil && len(sectors) > 0 && before.Sector == sectors[0].Sector {
		sectors = append(sectors, before)
	}
	for _, s := range sectors {
		if f := s.Fighters; f != nil && f.Owner != "" && f.Owner != "yours" {
			n.Sector = events.Ptr(s.Sector)
			if n.Who == "" {
				n.Who = f.Owner
			}
			return
		}
	}
	if len(sectors) > 0 && n.Sector == nil {
		n.Sector = events.Ptr(sectors[0].Sector)
	}
}

// autoWarpRe is the autopilot entering a sector.
var autoWarpRe = regexp.MustCompile(`^Auto Warping to sector (\d+)`)

// "What sector is the port in? [83] 83": the default, then the answer.
var portAskRe = regexp.MustCompile(`^What sector is the port in\?`)

var portSectorRe = regexp.MustCompile(`^What sector is the port in\? \[(\d+)\] ?(\d*)$`)

// portSector fills in where a port report's port is: the sector asked
// for at the computer's port report prompt, still on screen above the
// report, or else the sector last displayed (where the player docked),
// if its port has the same name.
func (d *Decoder) portSector(p *events.Port, t *events.Turn) {
	for i := len(t.Screen) - 1; i >= 0 && p.Sector == nil; i-- {
		l := strings.TrimSpace(t.Screen[i])
		if strings.HasPrefix(l, "Commerce report for "+p.Name+":") {
			// the prompt, if any, is just above the report, maybe with
			// a blank line between
			j := i - 1
			for j > 0 && strings.TrimSpace(t.Screen[j]) == "" {
				j--
			}
			if j >= 0 {
				if m := portSectorRe.FindStringSubmatch(strings.TrimSpace(t.Screen[j])); m != nil {
					n, _ := atoi(m[1])
					if m[2] != "" {
						n, _ = atoi(m[2])
					}
					p.Sector = &n
				}
			}
			break
		}
	}
	s := d.sector
	if s == nil || s.Port == nil || s.Port.Name != p.Name {
		return
	}
	if p.Sector == nil || *p.Sector == s.Sector {
		p.Sector, p.Class = events.Ptr(s.Sector), events.Ptr(s.Port.Class)
	}
}

// Sector returns the last sector displayed, or nil.
func (d *Decoder) Sector() *events.Sector { return d.sector }

// movedTo is the sector typed at the move's "To which Sector" prompt
// that this turn answers.
func movedTo(prev, t *events.Turn) (int, bool) {
	if prev == nil || !strings.HasPrefix(strings.TrimSpace(prev.Prompt.Line), "To which Sector") {
		return 0, false
	}
	return atoi(strings.TrimSpace(strings.TrimSuffix(t.Keys, "\r")))
}
