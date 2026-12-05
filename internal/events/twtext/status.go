package twtext

import (
	"regexp"
	"strings"

	"github.com/mrdon/twvault/internal/events"
)

// Ranks are the titles printed before a trader's name, longest first so
// "Lieutenant Commander" wins over "Lieutenant". From TW2002 1.03d; the
// evil path's top titles (Notorious Pirate up) are TWGS's DEFEVIL.RNK
// list, which matches the "Galactic Scourge" a 1.03d thief at -300
// alignment showed in a rival season: without them a thief's title
// was read as part of its name.
var Ranks = []string{
	"Enemy of the People", "Enemy of Humankind", "Enemy of the State",
	"Galactic Scourge", "Notorious Pirate", "Heinous Overlord",
	"Dread Pirate", "Prime Evil",
	"Lieutenant Commander", "Chief Warrant Officer", "Nuisance 3rd Class",
	"Nuisance 2nd Class", "Nuisance 1st Class", "Smuggler 3rd Class",
	"Smuggler 2nd Class", "Smuggler 1st Class", "Private 1st Class",
	"Gunnery Sergeant", "Menace 3rd Class", "Menace 2nd Class",
	"Menace 1st Class", "Infamous Pirate", "Lieutenant J.G.",
	"Smuggler Savant", "Warrant Officer", "Staff Sergeant", "Sergeant Major",
	"Lance Corporal", "Fleet Admiral", "1st Sergeant", "Rear Admiral",
	"Vice Admiral", "Lieutenant", "Commodore", "Annoyance", "Terrorist",
	"Commander", "Civilian", "Corporal", "Sergeant", "Captain", "Private",
	"Admiral", "Ensign", "Robber", "Pirate",
}

var (
	infoRe    = regexp.MustCompile(`^(Trader Name|Rank and Exp|Times Blown Up|Corp|Ship Name|Ship Info|Current Sector|Turns left|Total Holds|Fighters|Shield points|Credits) *[:#] ?(.*)$`)
	expRe     = regexp.MustCompile(`^([\d,]+) points, Alignment=(-?[\d,]+)`)
	shipTypRe = regexp.MustCompile(`^(.*?) Ported=`)
	cargoRe   = regexp.MustCompile(`(Fuel Ore|Organics|Equipment|Colonists|Empty)=([\d,]+)`)
	holdsRe   = regexp.MustCompile(`^([\d,]+)`)
	// "You have 263 credits and 15 empty cargo holds." (port trading)
	creditsRe = regexp.MustCompile(`^You have ([\d,]+) credits and ([\d,]+) empty cargo holds\.`)
	// Equipment lines of the info display, two to a line at most:
	// "Mines          : 3                Marker Beacons : 2",
	// "LongRange Scan : Holographic Scanner". 1.03d lists only what the
	// ship has.
	gearRe = regexp.MustCompile(`(Mines|Marker Beacons|Genesis Torps|Atomic Detn\.|Corbomite Level|Cloaking Device|Ether Probes|Mine Disruptors|LongRange Scan|Psychic Probe|Planet Scanner) *: ([\d,]+|Yes|Density Scanner|Holographic Scanner)`)
	// "One turn deducted, 56 turns left." / "You have 59 turns this Stardate."
	turnsRe = regexp.MustCompile(`(?:turns? deducted, |^You have )([\d,]+) turns (?:left|this Stardate)`)
)

// ParseStatus returns what text showed of the player's own state: the
// info (I) display, port trading's credit lines and turn counts. It is
// nil when text shows none of it. When several lines give a value, the
// last wins.
func ParseStatus(text string) *events.Status {
	s := &events.Status{}
	s.Source = events.SourceText
	found := false
	info := false
	for _, l := range lines(text) {
		if m := creditsRe.FindStringSubmatch(l); m != nil {
			c, _ := atoi(m[1])
			e, _ := atoi(m[2])
			s.Credits, s.HoldsEmpty = events.Ptr(int64(c)), &e
			found = true
			continue
		}
		if m := turnsRe.FindStringSubmatch(l); m != nil {
			n, _ := atoi(m[1])
			s.Turns = &n
			found = true
			continue
		}
		if info {
			for _, g := range gearRe.FindAllStringSubmatch(l, -1) {
				gear(s.Gear, g[1], g[2])
			}
		}
		m := infoRe.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		if m[1] == "Trader Name" {
			// The display leaves out what the ship has none of.
			info = true
			s.Gear, s.Shields = &events.Gear{}, events.Ptr(0)
		}
		if !info { // the labels are only trusted inside an info display
			continue
		}
		found = true
		infoField(s, m[1], strings.TrimSpace(m[2]))
		if m[1] == "Credits" {
			info = false // the display's last line: a sector's "Mines" is not the ship's
		}
	}
	if !found {
		return nil
	}
	return s
}

func infoField(s *events.Status, label, v string) {
	num := func() *int {
		if n, ok := atoi(v); ok {
			return &n
		}
		return nil
	}
	switch label {
	case "Trader Name":
		s.Rank, s.Trader = splitRank(v)
	case "Rank and Exp":
		if m := expRe.FindStringSubmatch(v); m != nil {
			e, _ := atoi(m[1])
			a, _ := atoi(m[2])
			s.Experience, s.Alignment = &e, &a
		}
	case "Times Blown Up":
		s.TimesBlownUp = num()
	case "Corp":
		if n, ok := atoi(strings.TrimSuffix(v, ",")); ok {
			s.Corp = &n
		}
	case "Ship Name":
		s.Ship = v
	case "Ship Info":
		if m := shipTypRe.FindStringSubmatch(v); m != nil {
			s.ShipType = m[1]
		}
	case "Current Sector":
		s.Sector = num()
	case "Turns left":
		s.Turns = num()
	case "Fighters":
		s.Fighters = num()
	case "Shield points":
		s.Shields = num()
	case "Credits":
		if n, ok := atoi(v); ok {
			s.Credits = events.Ptr(int64(n))
		}
	case "Total Holds":
		holds(s, v)
	}
}

// gear sets one equipment line's value.
func gear(g *events.Gear, label, v string) {
	n, _ := atoi(v)
	switch label {
	case "Mines":
		g.Mines = n
	case "Marker Beacons":
		g.Beacons = n
	case "Genesis Torps":
		g.GenesisTorpedoes = n
	case "Atomic Detn.":
		g.AtomicDetonators = n
	case "Corbomite Level":
		g.Corbomite = n
	case "Cloaking Device":
		g.Cloaks = n
	case "Ether Probes":
		g.EtherProbes = n
	case "Mine Disruptors":
		g.MineDisruptors = n
	case "Psychic Probe":
		g.PsychicProbe = v == "Yes"
	case "Planet Scanner":
		g.PlanetScanner = v == "Yes"
	case "LongRange Scan":
		g.Scanner = "density"
		if v == "Holographic Scanner" {
			g.Scanner = "holo"
		}
	}
}

// holds reads "20 - Fuel Ore=5 Organics=3 Colonists=2 Empty=10"; the
// display leaves out products the player has none of.
func holds(s *events.Status, v string) {
	if m := holdsRe.FindStringSubmatch(v); m != nil {
		n, _ := atoi(m[1])
		s.Holds = &n
	}
	c := &events.Cargo{}
	col := 0
	for _, m := range cargoRe.FindAllStringSubmatch(v, -1) {
		n, _ := atoi(m[2])
		switch m[1] {
		case "Fuel Ore":
			c.FuelOre = n
		case "Organics":
			c.Organics = n
		case "Equipment":
			c.Equipment = n
		case "Colonists":
			col = n
		case "Empty":
			s.HoldsEmpty = &n
		}
	}
	s.Cargo, s.Colonists = c, &col
}

// splitRank splits "Civilian Tester" into rank and name.
func splitRank(v string) (rank, name string) {
	for _, r := range Ranks {
		if strings.HasPrefix(v, r+" ") {
			return r, strings.TrimSpace(v[len(r):])
		}
	}
	return "", v
}
