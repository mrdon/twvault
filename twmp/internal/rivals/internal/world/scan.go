package world

import (
	"encoding/json"
	"slices"

	"github.com/mrdon/twvault/internal/events"
)

// Sectors seen from afar: a holo scan shows the sectors next to the
// ship, an ether probe the sectors on its way. Neither display lists a
// sector's warps, so they are kept apart from Sectors (which the rival
// plans routes and pairs over) until the ship gets there.

// scan folds in a holo scan or a probe's report. A density scan names
// no ports, so it adds nothing.
func (w *World) scan(s *events.Scan) {
	if s.Kind == "density" {
		w.density(s)
	}
	if s.Kind != "holo" && s.Kind != "probe" {
		return
	}
	prev := w.Here // a probe leaves from the ship's sector
	for i := range s.Sectors {
		ss := &s.Sectors[i]
		v := ss.SectorView
		if w.Scanned == nil {
			w.Scanned = map[int]*events.SectorView{}
		}
		w.Scanned[v.Sector] = &v
		w.see(&v)
		w.dangerFrom(&v)
		if p := v.Port; p != nil && p.Trade != "" {
			pi := w.port(v.Sector)
			pi.Name, pi.Class, pi.Trade = p.Name, p.Class, p.Trade
		}
		if s.Kind == "probe" && prev != 0 {
			// The probe warped from prev to here: a warp one way.
			w.link(prev, v.Sector)
		}
		prev = v.Sector
	}
	if s.Kind == "holo" {
		w.MarkHolo()
	}
}

// MarkHolo records a holo scan from the ship's sector.
func (w *World) MarkHolo() {
	if w.HoloAt == nil {
		w.HoloAt = map[int]bool{}
	}
	w.HoloAt[w.Here] = true
}

func hostile(d *events.Deployed) bool { return d != nil && d.Count > 0 && d.Owner != "yours" }

func (w *World) danger(s int) {
	if w.Danger == nil {
		w.Danger = map[int]bool{}
	}
	w.Danger[s] = true
}

func (w *World) link(from, to int) {
	if w.Links == nil {
		w.Links = map[int][]int{}
	}
	if !slices.Contains(w.Links[from], to) {
		w.Links[from] = append(w.Links[from], to)
	}
}

// applyScan decodes a scan event.
func (w *World) applyScan(line []byte) {
	var s events.Scan
	if json.Unmarshal(line, &s) == nil {
		w.scan(&s)
	}
}

// Scanner is the ship's long range scanner ("holo", "density"), "" if
// none or unknown.
func (w *World) Scanner() string {
	if w.Status.Gear == nil {
		return ""
	}
	return w.Status.Gear.Scanner
}

// Probes is the ether probes aboard, 0 if unknown.
func (w *World) Probes() int {
	if w.Status.Gear == nil {
		return 0
	}
	return w.Status.Gear.EtherProbes
}

// WantHolo says whether a holo scan here (one turn) would show sectors
// the rival knows nothing of yet.
func (w *World) WantHolo() bool {
	if w.Scanner() != "holo" || w.HoloAt[w.Here] || w.Sectors[w.Here] == nil {
		return false
	}
	for _, n := range w.Sectors[w.Here].Warps {
		if !w.Seen(n) && w.Scanned[n] == nil {
			return true
		}
	}
	return false
}

// MaxSector is the highest sector number the rival has heard of: about
// the universe's size, once a few sectors are known.
func (w *World) MaxSector() int {
	m := 0
	for _, id := range w.SectorIDs() {
		m = max(m, id)
		for _, n := range w.Sectors[id].Warps {
			m = max(m, n)
		}
	}
	for id := range w.Scanned {
		m = max(m, id)
	}
	return m
}
