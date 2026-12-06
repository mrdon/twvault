package twtext

import (
	"regexp"
	"strings"

	"github.com/mrdon/twvault/internal/events"
)

// A planet scanner (1.03d, from the Hardware Emporium) adds the
// planets' defences to the list the game shows as a landing begins, for
// one planet too, before it asks "Land on which planet <Q to abort> ?";
// Q there lands nowhere. Captured December 2026
// (testdata/103d_planet_scan.jsonl):
//
//	Registry# and Planet Name                    Citadel RLvl Fighters QCanRLvl Cls
//	-------------------------------------------------------------------------------
//	    <  3> Fort                               Level 3   0%   2,500     40%    M
//	          Owned by: Ann One
//	    <  5> Lone Two                             None    0%       0    None    M
//	    <  7> Shield Bay                         <<<< SHIELDED PLANET >>>>
//
// RLvl is the military reaction, QCanRLvl the quasar cannon's
// atmospheric level ("None" without a cannon); a shielded planet (a
// level 5 citadel's shields) shows nothing more, not even its owner.
var (
	scanHeadRe = regexp.MustCompile(`(?m)^Registry# and Planet Name +Citadel RLvl Fighters QCanRLvl Cls`)
	scanRowRe  = regexp.MustCompile(`^ *< *(\d+)> (.*?) +(?:(None|Level +\d+) +(\d+)% +([\d,]+) +(None|\d+%) +(\S+)|(<<<< SHIELDED PLANET >>>>))$`)
	scanOwnRe  = regexp.MustCompile(`^ +Owned by: *(.*?)\s*$`)
)

// ParsePlanetScan reads a planet scanner's list from a turn's text, or
// returns nil.
func ParsePlanetScan(text string) *events.PlanetScan {
	loc := scanHeadRe.FindStringIndex(text)
	if loc == nil {
		return nil
	}
	ps := &events.PlanetScan{}
	ps.Source = events.SourceText
	for _, line := range strings.Split(text[loc[1]:], "\n") {
		line = strings.TrimRight(line, " \r")
		if m := scanRowRe.FindStringSubmatch(line); m != nil {
			n, _ := atoi(m[1])
			p := events.ScanPlanet{Number: n, Name: strings.TrimSpace(m[2])}
			if m[8] != "" {
				p.Shielded = true
			} else {
				if lv, ok := strings.CutPrefix(m[3], "Level"); ok {
					p.Citadel, _ = atoi(strings.TrimSpace(lv))
				}
				p.MilitaryReaction, _ = atoi(m[4])
				p.Fighters, _ = atoi(m[5])
				if a, ok := strings.CutSuffix(m[6], "%"); ok {
					v, _ := atoi(a)
					p.QCannonAtmos = &v
				}
				p.Class = m[7]
			}
			ps.Planets = append(ps.Planets, p)
			continue
		}
		if m := scanOwnRe.FindStringSubmatch(line); m != nil && len(ps.Planets) > 0 && m[1] != "" {
			ps.Planets[len(ps.Planets)-1].Owner = m[1]
		}
	}
	if len(ps.Planets) == 0 {
		return nil
	}
	return ps
}
