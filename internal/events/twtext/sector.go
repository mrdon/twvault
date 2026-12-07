// Package twtext parses what TradeWars prints into semantic events.
// Version-specific decoders build on it: the screens it reads changed
// little between versions, while the data files changed completely.
//
// Every parser takes a turn's text (ANSI stripped) and only reports what
// that text showed the player, so its events are fog-of-war safe.
package twtext

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/mrdon/twvault/internal/events"
)

// lines splits text into lines with trailing blanks trimmed.
func lines(text string) []string {
	ls := strings.Split(text, "\n")
	for i, l := range ls {
		ls[i] = strings.TrimRight(l, " \t\r")
	}
	return ls
}

// atoi parses a number that may have thousands separators.
func atoi(s string) (int, bool) {
	n, err := strconv.Atoi(strings.ReplaceAll(strings.TrimSpace(s), ",", ""))
	return n, err == nil
}

var (
	// "Sector  : 83 in Cymbeline (unexplored)." The cluster is
	// "uncharted space" outside named clusters in some versions.
	sectorRe = regexp.MustCompile(`^Sector  ?: (\d+) in (.+?)( \(unexplored\))?\.?$`)
	// "Warps to Sector(s) :  2 - (3) - 4": 3.x brackets unexplored ones.
	warpsRe = regexp.MustCompile(`^Warps to Sector\(s\) ?: (.*)$`)
	// A labelled line, "Ports   : ...", or its continuation, indented.
	labelRe = regexp.MustCompile(`^([A-Za-z][A-Za-z ]{0,8}?) *: ?(.*)$`)
	contRe  = regexp.MustCompile(`^ {8,}(\S.*)$`)
	// "Sol, Class 0", "Stargate Alpha I, Class 9 (StarDock)", or with
	// the trades, "Gitosy, Class 2 (BSB)" (later versions, and 1.03d's
	// port-trade-display mode). The trade comes from the class either way.
	portRe   = regexp.MustCompile(`^(.+?), Class (\d+)(?: \((.+)\))?`)
	planetRe = regexp.MustCompile(`^(?:<<<< )?(.*?) ?\(([A-Z])\)(?: >>>>)?`)
	// "Joe [3], w/ 30 ftrs," (3 is a corp) or the Ferrengi's "with".
	traderRe = regexp.MustCompile(`^(.+?)(?: \[(\d+)\])?, w(?:/|ith) ([\d,]+) ftrs,?$`)
	shipRe   = regexp.MustCompile(`^in (.+?)(?: \((.+)\))?,?$`)
	countRe  = regexp.MustCompile(`^([\d,]+)\s*(.*)$`)
	navHazRe = regexp.MustCompile(`^(\d+)%`)
)

// PortTrade is the products a port class buys (B) and sells (S), in the
// order fuel ore, organics, equipment. Classes 0 and 9 are special ports.
var PortTrade = map[int]string{1: "BBS", 2: "BSB", 3: "SBB", 4: "SSB",
	5: "SBS", 6: "BSS", 7: "SSS", 8: "BBB"}

// ParseSectors returns each sector display in text: a "Sector  :" line
// through its "Warps to Sector(s)" line.
func ParseSectors(text string) []*events.Sector {
	full, _ := parseDisplays(text)
	return full
}

// ParseSightings returns the sector displays in text that have no warps
// line: what holo scans and ether probes show. They end at the next
// display, or at the first line that is not part of one.
func ParseSightings(text string) []events.SectorView {
	_, partial := parseDisplays(text)
	return partial
}

// parseDisplays returns the sector displays in text, those with warps
// and those without.
func parseDisplays(text string) (full []*events.Sector, partial []events.SectorView) {
	var cur *events.Sector
	var label string // the field continuation lines belong to
	end := func() {
		if cur != nil {
			partial = append(partial, cur.SectorView)
		}
		cur = nil
	}
	for _, l := range lines(text) {
		if m := sectorRe.FindStringSubmatch(l); m != nil {
			end()
			n, _ := atoi(m[1])
			cur = &events.Sector{SectorView: events.SectorView{Sector: n, Cluster: m[2],
				Unexplored: m[3] != ""}, Warps: []int{}}
			cur.Source = events.SourceText
			label = ""
			continue
		}
		if cur == nil {
			continue
		}
		if m := warpsRe.FindStringSubmatch(l); m != nil {
			cur.Warps = parseWarps(m[1])
			full = append(full, cur)
			cur = nil
			continue
		}
		if l == "" {
			continue
		}
		if m := contRe.FindStringSubmatch(l); m != nil && label != "" {
			sectorField(cur, label, m[1])
			continue
		}
		if m := labelRe.FindStringSubmatch(l); m != nil {
			label = strings.TrimSpace(m[1])
			sectorField(cur, label, strings.TrimSpace(m[2]))
			continue
		}
		if outside.MatchString(l) {
			end()
			continue
		}
		cur.Unparsed = append(cur.Unparsed, l)
	}
	end()
	return full, partial
}

// outside matches lines that end a display without warps: the probe's
// reports and the prompt after.
var outside = regexp.MustCompile(`^Probe |^Command \[`)

func parseWarps(s string) []int {
	warps := []int{}
	for _, f := range strings.Split(s, "-") {
		if n, ok := atoi(strings.Trim(strings.TrimSpace(f), "()")); ok {
			warps = append(warps, n)
		}
	}
	return warps
}

// sectorField applies one labelled value (or a continuation of one).
func sectorField(s *events.Sector, label, v string) {
	switch label {
	case "Beacon":
		s.Beacon = v
	case "Ports":
		if m := portRe.FindStringSubmatch(v); m != nil {
			class, _ := atoi(m[2])
			s.Port = &events.PortSummary{Name: m[1], Class: class, Trade: PortTrade[class]}
			return
		}
		// 1.03d's warning where a port was destroyed, over four lines:
		// "<=-DANGER-=> Scanners indicate massive debris and heavy",
		// "radiation due to recent destruction of the", ...
		if strings.HasPrefix(v, "<=-DANGER-=>") {
			s.PortDestroyed = true
			return
		}
		if s.PortDestroyed {
			return
		}
		s.Unparsed = append(s.Unparsed, "Ports   : "+v)
	case "Planets":
		if m := planetRe.FindStringSubmatch(v); m != nil {
			s.Planets = append(s.Planets, events.Planet{Name: m[1], Class: m[2], Shielded: strings.HasSuffix(v, "(Shielded)")})
			return
		}
		s.Unparsed = append(s.Unparsed, "Planets : "+v)
	case "Traders", "Ferrengi", "Aliens", "Federals", "Ships":
		sectorShip(s, label, v)
	case "Fighters", "Mines":
		d := parseDeployed(v)
		if d == nil {
			s.Unparsed = append(s.Unparsed, label+": "+v)
		} else if label == "Fighters" {
			s.Fighters = d
		} else {
			s.Mines = d
		}
	case "NavHaz":
		if m := navHazRe.FindStringSubmatch(v); m != nil {
			n, _ := atoi(m[1])
			s.NavHaz = &n
		}
	default:
		s.Unparsed = append(s.Unparsed, label+": "+v)
	}
}

// shipKinds are the sector display's non-player ship labels.
var shipKinds = map[string]string{"Ferrengi": "ferrengi", "Aliens": "alien", "Federals": "federal"}

// sectorShip adds a ship line ("Name, w/ N ftrs,") or attaches an "in
// Ship (Type)" line to the ship before it.
func sectorShip(s *events.Sector, label, v string) {
	list := &s.Traders
	if label == "Ships" {
		list = &s.Ships
	}
	if m := shipRe.FindStringSubmatch(v); m != nil && len(*list) > 0 {
		t := &(*list)[len(*list)-1]
		t.Ship, t.ShipType = m[1], m[2]
		return
	}
	t := events.Trader{Name: v, Kind: shipKinds[label]}
	if m := traderRe.FindStringSubmatch(v); m != nil {
		t.Name = m[1]
		if t.Kind == "" {
			t.Rank, t.Name = splitRank(t.Name)
		}
		if m[2] != "" {
			c, _ := atoi(m[2])
			t.Corp = &c
		}
		if n, ok := atoi(m[3]); ok {
			t.Fighters = &n
		}
	}
	*list = append(*list, t)
}

// parseDeployed reads "30 (yours) [Defensive]" or "5 (belong to Joe)".
func parseDeployed(v string) *events.Deployed {
	m := countRe.FindStringSubmatch(v)
	if m == nil {
		return nil
	}
	n, _ := atoi(m[1])
	d := &events.Deployed{Count: n}
	rest := m[2]
	if i, j := strings.Index(rest, "("), strings.Index(rest, ")"); i >= 0 && j > i {
		owner := rest[i+1 : j]
		owner = strings.TrimPrefix(owner, "belong to ")
		d.Owner = owner
	}
	if i, j := strings.Index(rest, "["), strings.Index(rest, "]"); i >= 0 && j > i {
		d.Mode = strings.ToLower(rest[i+1 : j])
	}
	return d
}
