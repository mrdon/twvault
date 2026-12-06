package twtext

import (
	"regexp"
	"strings"

	"github.com/mrdon/twvault/internal/events"
)

var (
	// "Sector  830 ==>     489     Warps : 6"
	densityRe = regexp.MustCompile(`^Sector\s+(\d+)\s+==>\s+([\d,]+)\s+Warps\s*:\s*(\d+)`)
	// "Select (H)olo Scan or (D)ensity Scan or (Q)uit? [D]"
	holoAskRe = regexp.MustCompile(`^Select \(H\)olo Scan`)
	probeRe   = regexp.MustCompile(`^Probe entering sector : (\d+)`)
	// Fighters in the sector it enters destroy a probe before it shows
	// the sector: "Probe entering sector : 846", then this (1.03d).
	probeDeadRe = regexp.MustCompile(`^Probe Destroyed!`)
)

// scan returns the scan in t, if it shows one: a density scan's table,
// or the sector displays without warps that a holo scan or probe shows.
func (d *Decoder) scan(t *events.Turn, prev *events.Turn) *events.Scan {
	s := &events.Scan{}
	s.Source = events.SourceText
	text := t.Text
	if i := strings.Index(text, "Relative Density Scan"); i >= 0 {
		s.Kind = "density"
		for _, l := range lines(text[i:]) {
			m := densityRe.FindStringSubmatch(strings.TrimSpace(l))
			if m == nil {
				continue
			}
			var e events.ScanSector
			e.Sector, _ = atoi(m[1])
			n, _ := atoi(m[2])
			w, _ := atoi(m[3])
			e.Density, e.WarpCount = &n, &w
			s.Sectors = append(s.Sectors, e)
		}
		return s
	}
	switch {
	case promptMatch(prev, holoAskRe) != nil && strings.EqualFold(strings.TrimSpace(t.Keys), "h"):
		s.Kind = "holo"
	default:
		if _, m := findLine(text, probeRe); m != nil {
			s.Kind = "probe"
		}
	}
	if s.Kind == "" {
		return nil
	}
	s.Sectors = []events.ScanSector{} // a probe dead on its first hop saw none
	for _, v := range ParseSightings(text) {
		s.Sectors = append(s.Sectors, events.ScanSector{SectorView: v})
	}
	if s.Kind == "probe" {
		s.DestroyedIn = probeDeath(text)
	}
	if len(s.Sectors) == 0 && s.DestroyedIn == nil {
		return nil
	}
	return s
}

// probeDeath is the sector a probe was destroyed entering: the last it
// entered before "Probe Destroyed!"; nil if it was not destroyed.
func probeDeath(text string) *int {
	last := 0
	for _, l := range lines(text) {
		l = strings.TrimSpace(l)
		if m := probeRe.FindStringSubmatch(l); m != nil {
			last, _ = atoi(m[1])
		} else if probeDeadRe.MatchString(l) && last != 0 {
			return &last
		}
	}
	return nil
}
