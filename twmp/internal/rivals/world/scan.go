package world

import (
	"encoding/json"
	"slices"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/knobs"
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
	if s.Kind == "probe" {
		w.Probe.Route = w.Probe.Route[:0]
		w.Probe.DiedIn = 0
		if d := s.DestroyedIn; d != nil {
			w.Probe.DiedIn = *d
			w.ProbeLost(*d)
		}
	}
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
		if s.Kind == "holo" && w.Here != 0 && v.Sector != w.Here {
			// A holo scan shows the sectors next door: a warp there from
			// here, though not their own warps.
			w.link(w.Here, v.Sector)
		}
		if s.Kind == "probe" && prev != 0 {
			// The probe warped from prev to here: a warp one way.
			w.link(prev, v.Sector)
		}
		prev = v.Sector
		if s.Kind == "probe" {
			w.Probe.Route = append(w.Probe.Route, v.Sector)
		}
	}
	if s.Kind == "holo" {
		w.MarkHolo()
	}
}

// Probing is what the rival's ether probes showed beyond the sectors
// themselves.
type Probing struct {
	// Route is the sectors the latest probe reported, in order. A probe
	// reports each sector it enters and self-destructs at its
	// destination; one that ends short was destroyed entering the next
	// sector ("Probe entering sector : 846 ... Probe Destroyed!",
	// measured in 1.03d): someone's fighters, any number of them, in
	// any mode. Today's.
	Route []int `json:"-"`
	// DiedIn is the sector the latest probe was destroyed entering, as
	// the scan event says (destroyed_in), 0 if it was not or the event
	// did not say: then the hunter reckons it from the course it
	// expected (goals/probe.go).
	DiedIn int `json:"-"`
	// Lost is the sectors a probe died entering, End those it died just
	// past (where to, unknown: the game's course left the one the rival
	// expected), with the day. Fighters often stay (planets, realms), so
	// they are remembered, but only for knobs.K.GuardDays, like guards.
	Lost map[int]string `json:"lost,omitempty"`
	End  map[int]string `json:"end,omitempty"`
}

// ProbeLost notes that a probe was destroyed entering sector s.
func (w *World) ProbeLost(s int) {
	if w.Probe.Lost == nil {
		w.Probe.Lost = map[int]string{}
	}
	w.Probe.Lost[s] = dayKey(w)
}

// ProbeEnded notes that a probe was destroyed just past sector s.
func (w *World) ProbeEnded(s int) {
	if w.Probe.End == nil {
		w.Probe.End = map[int]string{}
	}
	w.Probe.End[s] = dayKey(w)
}

func (w *World) probeFresh(date string, ok bool) bool {
	return ok && w.Age(date) < knobs.K.GuardDays
}

// ProbeStops says whether a probe sent into sector s would be destroyed
// there: someone else's fighters were seen in it, or a probe died
// entering it lately. Toll fighters and a lone flag destroy a probe
// too, though a ship may pass them.
func (w *World) ProbeStops(s int) bool {
	_, guarded := w.Guards[s]
	d, ok := w.Probe.Lost[s]
	return guarded || w.probeFresh(d, ok)
}

// ProbeEnds says whether a probe died just past sector s lately: one
// may go there, but no course is trusted beyond it.
func (w *World) ProbeEnds(s int) bool {
	d, ok := w.Probe.End[s]
	return w.probeFresh(d, ok)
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

// Warps is the warps out of sector s known: as displayed, from the warp
// map (a player's helper only), or those probes were seen to take. A probe follows the game's shortest
// course, which these approximate.
func (w *World) Warps(s int) []int { return w.warps(s) }

// ProbeDeaths is the sectors where probes died lately, entering them or
// just past them, in order.
func (w *World) ProbeDeaths() []int {
	var out []int
	for _, s := range sortedKeys(w.Probe.Lost) {
		if w.ProbeStops(s) {
			out = append(out, s)
		}
	}
	for _, s := range sortedKeys(w.Probe.End) {
		if w.ProbeEnds(s) && !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	slices.Sort(out)
	return out
}
