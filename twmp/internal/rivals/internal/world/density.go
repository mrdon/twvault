package world

import "github.com/mrdon/twvault/internal/events"

// A density scan (no turns) reads the sectors next door by mass: 40 a
// ship, 100 a port, 500 a planet, 5 a fighter, 20 a mine (GUIDES.md;
// a cloaked ship adds nothing, probed). What is left after the port
// and guards the rival knows of, from 40 up in the hundreds, is likely
// a ship: a blip a hunter goes to look at. Blips last the day.
func (w *World) density(s *events.Scan) {
	for _, ss := range s.Sectors {
		if ss.Density == nil {
			continue
		}
		rest := *ss.Density
		if w.Ports[ss.Sector] != nil || w.Sectors[ss.Sector] != nil && w.Sectors[ss.Sector].Port != nil {
			rest -= 100
		}
		if g, ok := w.Guards[ss.Sector]; ok {
			rest -= 5 * g.Count
		}
		rest -= 20 * w.MinesIn(ss.Sector)
		if rest%100 >= 40 && rest%500 < 400 {
			if w.Blips == nil {
				w.Blips = map[int]bool{}
			}
			w.Blips[ss.Sector] = true
		} else {
			delete(w.Blips, ss.Sector)
		}
	}
}

// Blip says whether a density scan today hinted at a ship in s.
func (w *World) Blip(s int) bool { return w.Blips[s] }
