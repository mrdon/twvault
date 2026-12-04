// Package world is what a rival believes about the game: built only
// from the L2 events its own session showed it (docs/events.md), so it
// knows no more than a player in its seat would. Apply folds in each
// event; the rest reads it.
//
// Nothing here iterates a Go map in an order that can reach a decision:
// readers sort, so the same events always give the same answers.
package world

import (
	"encoding/json"
	"slices"

	"github.com/mrdon/twvault/internal/events"
)

// World is a rival's beliefs.
type World struct {
	Status  events.Status          // the latest known value of each field
	Sectors map[int]*events.Sector // the latest display of each sector seen
	Ports   map[int]*PortInfo      // what it has learned about ports
	Here    int                    // the sector the ship is in, 0 before any is known

	// TurnsAtLogin is the turns left when the day's play began (nil
	// until known): turns used is that less Status.Turns.
	TurnsAtLogin *int
	// CreditsAtLogin likewise, for reports.
	CreditsAtLogin *int64

	Notices []events.Notice // what happened to the rival today, in order
	Trades  []events.Trade  // completed trades today
	Busted  map[int]bool    // ports it was caught stealing at
	Mail    []events.Msg    // mail and messages read today
	News    []events.News   // the Daily Journal entries seen
}

// PortInfo is a port's class and trades as seen, and the latest
// report's amounts.
type PortInfo struct {
	Sector  int
	Name    string
	Class   int
	Trade   string // "BBS": buys or sells fuel ore, organics, equipment
	Report  []events.Product
	Visited bool // the rival traded or docked there
}

// New returns an empty world.
func New() *World {
	return &World{Sectors: map[int]*events.Sector{}, Ports: map[int]*PortInfo{}, Busted: map[int]bool{}}
}

// Apply folds in one event (its type and JSON line). Events it doesn't
// know are ignored, so new kinds in the stream break nothing.
func (w *World) Apply(typ string, line []byte) {
	switch typ {
	case events.TypeStatus:
		var s events.Status
		if json.Unmarshal(line, &s) == nil {
			w.merge(&s)
		}
	case events.TypeSector:
		var s events.Sector
		if json.Unmarshal(line, &s) == nil {
			w.sector(&s)
		}
	case events.TypePort:
		var p events.Port
		if json.Unmarshal(line, &p) == nil && p.Sector != nil {
			pi := w.port(*p.Sector)
			pi.Name, pi.Report = p.Name, p.Products
			if p.Class != nil {
				pi.Class = *p.Class
			}
		}
	case events.TypeTrade:
		var t events.Trade
		if json.Unmarshal(line, &t) == nil && t.Step == events.TradeDone {
			w.Trades = append(w.Trades, t)
			if w.Here != 0 {
				w.port(w.Here).Visited = true
			}
		}
	case events.TypeNotice:
		var n events.Notice
		if json.Unmarshal(line, &n) == nil {
			w.Notices = append(w.Notices, n)
			if n.Kind == "busted" && w.Here != 0 {
				w.Busted[w.Here] = true
			}
		}
	case events.TypeMsg:
		var m events.Msg
		if json.Unmarshal(line, &m) == nil {
			w.Mail = append(w.Mail, m)
		}
	case events.TypeNews:
		var n events.News
		if json.Unmarshal(line, &n) == nil {
			w.News = append(w.News, n)
		}
	case events.TypeDone:
		var d events.Done
		if json.Unmarshal(line, &d) == nil && d.Sector != nil && d.Action == "move" {
			w.Here = *d.Sector
		}
	}
}

func (w *World) merge(s *events.Status) {
	st := &w.Status
	if s.Trader != "" {
		st.Trader = s.Trader
	}
	if s.Ship != "" {
		st.Ship, st.ShipType = s.Ship, s.ShipType
	}
	set(&st.Sector, s.Sector)
	set(&st.Turns, s.Turns)
	set(&st.Credits, s.Credits)
	set(&st.Holds, s.Holds)
	set(&st.HoldsEmpty, s.HoldsEmpty)
	set(&st.Colonists, s.Colonists)
	set(&st.Fighters, s.Fighters)
	set(&st.Shields, s.Shields)
	set(&st.Alignment, s.Alignment)
	set(&st.Experience, s.Experience)
	if s.Cargo != nil {
		st.Cargo = s.Cargo
	}
	if s.Gear != nil {
		st.Gear = s.Gear
	}
	if s.ShipLimits != nil {
		st.ShipLimits = s.ShipLimits
	}
	if s.Sector != nil {
		w.Here = *s.Sector
	}
}

func set[T any](dst **T, src *T) {
	if src != nil {
		v := *src
		*dst = &v
	}
}

func (w *World) sector(s *events.Sector) {
	if old := w.Sectors[s.Sector]; old != nil && len(s.Warps) == 0 {
		s.Warps = old.Warps // a display without warps keeps the known ones
	}
	w.Sectors[s.Sector] = s
	w.Here = s.Sector
	if p := s.Port; p != nil && p.Trade != "" {
		pi := w.port(s.Sector)
		pi.Name, pi.Class, pi.Trade = p.Name, p.Class, p.Trade
	}
}

func (w *World) port(sector int) *PortInfo {
	pi := w.Ports[sector]
	if pi == nil {
		pi = &PortInfo{Sector: sector}
		w.Ports[sector] = pi
	}
	return pi
}

// StartDay marks the day's starting turns and credits, once the status
// after login is known.
func (w *World) StartDay() {
	set(&w.TurnsAtLogin, w.Status.Turns)
	set(&w.CreditsAtLogin, w.Status.Credits)
}

// TurnsUsed is the turns spent since StartDay.
func (w *World) TurnsUsed() int {
	if w.TurnsAtLogin == nil || w.Status.Turns == nil {
		return 0
	}
	return *w.TurnsAtLogin - *w.Status.Turns
}

// Turns is the turns left, -1 if unknown.
func (w *World) Turns() int {
	if w.Status.Turns == nil {
		return -1
	}
	return *w.Status.Turns
}

// Credits is the credits aboard, 0 if unknown.
func (w *World) Credits() int64 {
	if w.Status.Credits == nil {
		return 0
	}
	return *w.Status.Credits
}

// SectorIDs lists the sectors seen, in order.
func (w *World) SectorIDs() []int {
	ids := make([]int, 0, len(w.Sectors))
	for id := range w.Sectors {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}
