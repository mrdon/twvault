package assist

import (
	"slices"
	"time"

	"github.com/mrdon/twvault/internal/events"
)

// The sector map's data: the ship's sector, its warps and their warps,
// with what the player knows of each. Fog of war holds as everywhere in
// the helper: a sector's contents come only from what the game showed
// the player (a display up close or a holo scan, a port report), and
// their own state (planets, where they were hit). A sector never shown
// carries its warps, a density reading if one was taken, and the rules
// anyone knows (FedSpace, the StarDock), nothing else.

// Nearby is the neighbourhood of the ship's sector for a sector map.
//
// Example (JSON):
//
//	{"sector":978,"here":{"s":978,"explored":true,"port":{"class":5,"trade":"SBS"}},
//	 "warps":[{"s":317,"explored":true,"port":{"class":4,"trade":"BSS"},
//	           "density":{"d":100,"days":0},
//	           "next":[{"s":339,"density":{"d":0,"days":3}},{"s":450,"explored":true,"planets":1,"density":{"d":500,"guess":true}}]},
//	          {"s":786,"one_way":true,"next":[]}]}
type Nearby struct {
	Sector int        `json:"sector"`
	Here   NearSector `json:"here"`
	Warps  []NearWarp `json:"warps"`
}

// NearWarp is a warp out of the ship's sector and the sectors past it
// (Next): its own warps, less the ship's sector and the other warps out
// of it, each sector listed once, under the first warp that reaches it.
type NearWarp struct {
	NearSector
	Next []NearSector `json:"next"`
}

// NearSector is what the player knows of one sector.
type NearSector struct {
	Sector int `json:"s"`
	// Explored: the game showed the sector's contents (a display up
	// close or a holo scan). Unexplored ones have no contents here.
	Explored bool `json:"explored,omitempty"`
	// Port as last shown (a display, or a port report); nil: none known.
	Port *NearPort `json:"port,omitempty"`
	// Planets seen there, Own of them the player's.
	Planets int `json:"planets,omitempty"`
	Own     int `json:"own,omitempty"`
	// Fighters and Mines seen there that aren't the player's.
	Fighters *events.Deployed `json:"fighters,omitempty"`
	Mines    *events.Deployed `json:"mines,omitempty"`
	// Traders seen there, by name.
	Traders []string `json:"traders,omitempty"`
	// Hit is why the sector is a hazard: the ship was hurt or destroyed
	// there (the notice's kind), the game avoids it, or the player's note
	// says avoid (hitNoted); "" if it isn't.
	Hit string `json:"hit,omitempty"`
	// Note is the player's own note on the sector (sector_notes.go).
	Note string `json:"note,omitempty"`
	Fed  bool   `json:"fed,omitempty"`  // FedSpace (1-10, the StarDock, a Federation display)
	Dock bool   `json:"dock,omitempty"` // the StarDock
	// DeadEnd: its warps are known and there is one.
	DeadEnd bool `json:"dead_end,omitempty"`
	// OneWay: its warps are known and none goes back to the sector it
	// was reached from (the ship's, for a warp; the warp's, past it).
	OneWay  bool         `json:"one_way,omitempty"`
	Density *NearDensity `json:"density,omitempty"`
}

// hitNoted is NearSector.Hit for a sector the player's note fences off.
const hitNoted = "noted avoid"

// NearPort is a port's class and what it trades ("BSS"; "" for class 0
// and the StarDock, which trade none of the three).
type NearPort struct {
	Class int    `json:"class"`
	Trade string `json:"trade,omitempty"`
}

// NearDensity is a sector's density: the latest scan reading, Days
// game days old, or (Guess) what the player saw there would weigh, at
// the masses scan.go uses.
type NearDensity struct {
	D     int  `json:"d"`
	Days  int  `json:"days,omitempty"`
	Guess bool `json:"guess,omitempty"`
}

// densityReading is a scan's reading of a sector, by game day: kept in
// the notebook so the map shows it on later calls.
type densityReading struct {
	D    int    `json:"d"`
	Date string `json:"date"`
}

// readDensities keeps each density a scan showed.
func (h *helper) readDensities(sc *events.Scan) {
	for _, ss := range sc.Sectors {
		if ss.Density == nil || ss.Sector == 0 {
			continue
		}
		if h.nb.Densities == nil {
			h.nb.Densities = map[int]densityReading{}
		}
		h.nb.Densities[ss.Sector] = densityReading{D: *ss.Density, Date: h.today()}
	}
}

// nearby is the View's Nearby, nil while the ship's sector or its
// warps are unknown.
func (h *helper) nearby() *Nearby {
	here := h.w.Here
	if here == 0 {
		return nil
	}
	out := &Nearby{Sector: here, Here: h.nearSector(here, 0), Warps: []NearWarp{}}
	ones := warpsOf(h.w, here)
	if len(ones) == 0 {
		return nil
	}
	listed := map[int]bool{here: true}
	for _, s := range ones {
		listed[s] = true
	}
	for _, s := range ones {
		w := NearWarp{NearSector: h.nearSector(s, here), Next: []NearSector{}}
		for _, n := range warpsOf(h.w, s) {
			if listed[n] {
				continue
			}
			listed[n] = true
			w.Next = append(w.Next, h.nearSector(n, s))
		}
		out.Warps = append(out.Warps, w)
	}
	return out
}

// nearSector is what the player knows of s, reached from `from` (0:
// none, for the ship's own sector).
func (h *helper) nearSector(s, from int) NearSector {
	w := h.w
	n := NearSector{Sector: s, Fed: h.fedSpace(s), Dock: s == w.StarDock()}
	if z, ok := h.nb.Hazards[s]; ok {
		n.Hit = z.Why
	} else if w.Avoids[s] {
		n.Hit = avoided
	} else if h.avoidNote(s) {
		n.Hit = hitNoted
	}
	n.Note = h.sectorNote(s)
	if ws := w.Warps(s); len(ws) > 0 {
		n.DeadEnd = len(ws) == 1
		n.OneWay = from != 0 && !slices.Contains(ws, from)
	}
	v := h.sectorView(s)
	n.Explored = v != nil
	if v != nil {
		if p := v.Port; p != nil && !v.PortDestroyed {
			n.Port = &NearPort{Class: p.Class, Trade: p.Trade}
		}
		n.Planets = len(v.Planets)
		if f := v.Fighters; f != nil && f.Count > 0 && f.Owner != "yours" {
			n.Fighters = f
		}
		if m := v.Mines; m != nil && m.Count > 0 && m.Owner != "yours" {
			n.Mines = m
		}
		for _, t := range v.Traders {
			n.Traders = append(n.Traders, t.Name)
		}
	}
	// A port report shown for a sector never displayed (the computer's
	// port list): the player was told of it.
	if p := w.Ports[s]; n.Port == nil && v == nil && p != nil {
		n.Port = &NearPort{Class: p.Class, Trade: p.Trade}
	}
	for _, p := range w.Estate.Planets {
		if p.Sector == s {
			n.Own++
		}
	}
	// Own planets the display didn't count (one never seen since it was
	// made) are planets there all the same.
	n.Planets = max(n.Planets, n.Own)
	n.Density = h.nearDensity(s, v)
	return n
}

// nearDensity is the latest reading of s, else a guess from what the
// player saw there (nothing seen: no guess).
func (h *helper) nearDensity(s int, v *events.SectorView) *NearDensity {
	if r, ok := h.nb.Densities[s]; ok {
		d := &NearDensity{D: r.D}
		if t, err := time.Parse(time.DateOnly, r.Date); err == nil && !h.w.Date.IsZero() {
			d.Days = max(daysBetween(t, h.w.Date), 0)
		}
		return d
	}
	if v == nil {
		return nil
	}
	d := massPlanet * len(v.Planets)
	if v.Port != nil && !v.PortDestroyed {
		d += massPort
	}
	if v.Fighters != nil {
		d += massFighter * v.Fighters.Count
	}
	return &NearDensity{D: d, Guess: true}
}
