package twtext

import (
	"regexp"
	"strings"

	"github.com/mrdon/twvault/internal/events"
)

// The player's navigation records: the computer's known universe,
// avoided sectors and inter-sector warps, and the deployed fighters
// list. A list may page with [Pause]: it is gathered until a turn ends
// at another prompt.

var (
	exploredHead = "You have explored the following sectors:"
	avoidsHead   = "<List Avoided Sectors>"
	noAvoidsLine = "No Sectors are currently being avoided."
	deployedHead = regexp.MustCompile(`^Deployed\s+Fighter\s+Scan$`)
	// "   211           1       Personal    Defensive          50";
	// toll fighters' mode is "Charge Toll" (registered 1.03d).
	deployedRow = regexp.MustCompile(`^(\d+)\s+([\d,]+)\s+(Personal|Corp)\s+(Defensive|Offensive|Charge Toll|Toll)(?:\s+([\d,]+))?$`)
	// "Sector 276 has warps to sector(s) :  955 - 122 - 569"
	computerWarpsRe = regexp.MustCompile(`^Sector (\d+) has warps to sector\(s\) :\s*([\d -]+)$`)
	numbersRe       = regexp.MustCompile(`^[\d\s]+$`)
)

// navList is a list being gathered across pages.
type navList struct {
	kind     string // explored, avoids, deployed
	sectors  []int
	deployed []events.DeployedSector
}

// nav returns the navigation events the turn ends, and a warps-only
// sector event for the computer's inter-sector warps.
func (d *Decoder) nav(t *events.Turn) []events.Semantic {
	var out []events.Semantic
	for _, l := range lines(t.Text) {
		l = strings.TrimSpace(l)
		switch {
		case l == exploredHead:
			d.list = &navList{kind: events.TypeExplored}
			continue
		case l == avoidsHead:
			d.list = &navList{kind: events.TypeAvoids}
			continue
		case deployedHead.MatchString(l):
			d.list = &navList{kind: events.TypeDeployed}
			continue
		}
		if m := computerWarpsRe.FindStringSubmatch(l); m != nil {
			n, _ := atoi(m[1])
			s := &events.Sector{SectorView: events.SectorView{Sector: n}}
			for _, w := range strings.Split(m[2], "-") {
				if v, ok := atoi(strings.TrimSpace(w)); ok {
					s.Warps = append(s.Warps, v)
				}
			}
			out = append(out, s)
		}
		if d.list != nil {
			d.list.add(l)
		}
	}
	if d.list != nil && t.Prompt.Kind != events.PromptPause {
		out = append(out, d.list.event())
		d.list = nil
	}
	return out
}

func (n *navList) add(l string) {
	switch n.kind {
	case events.TypeDeployed:
		if m := deployedRow.FindStringSubmatch(l); m != nil {
			s, _ := atoi(m[1])
			c, _ := atoi(m[2])
			mode := strings.ToLower(m[4])
			if strings.HasSuffix(mode, "toll") {
				mode = "toll"
			}
			ds := events.DeployedSector{Sector: s, Count: c, Owner: strings.ToLower(m[3]), Mode: mode}
			if m[5] != "" {
				v, _ := atoi(m[5])
				ds.Tolls = &v
			}
			n.deployed = append(n.deployed, ds)
		}
	default:
		if l == "" || l == noAvoidsLine || !numbersRe.MatchString(l) {
			return
		}
		for _, f := range strings.Fields(l) {
			if v, ok := atoi(f); ok {
				n.sectors = append(n.sectors, v)
			}
		}
	}
}

func (n *navList) event() events.Semantic {
	switch n.kind {
	case events.TypeExplored:
		return &events.Explored{Sectors: nonNil(n.sectors)}
	case events.TypeAvoids:
		return &events.Avoids{Sectors: nonNil(n.sectors)}
	}
	ds := n.deployed
	if ds == nil {
		ds = []events.DeployedSector{}
	}
	return &events.DeployedList{Item: "fighters", Sectors: ds}
}

// nonNil keeps an empty list a list in JSON.
func nonNil(s []int) []int {
	if s == nil {
		return []int{}
	}
	return s
}
