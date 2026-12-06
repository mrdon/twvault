package world

import (
	"strings"

	"github.com/mrdon/twvault/twmp/internal/rivals/internal/knobs"

	"github.com/mrdon/twvault/internal/events"
)

// What a hunter can tell about other traders' ships: where each was
// seen, with how many fighters, and its class, from which the
// Shipyards' catalogue gives its odds and the most shields it can
// carry. Shields are never shown, so a hunter assumes the most.

// Prey is another trader's ship as last seen.
type Prey struct {
	Name     string
	Sector   int
	Fighters int
	ShipType string
	Age      int // days since it was seen there
	Grudge   int // what it has done to the rival lately, 0 if nothing
	// Rested: the rival destroyed its ship lately (knobs.K.HuntRest).
	Rested bool
	// Experience is from today's rankings, -1 if not listed: a trader
	// who has traded a lot has had the chance to get rich.
	Experience int
	// Bare: the hunter's attack killed some of its fighters, so its
	// shields are gone (they absorb first); never shown otherwise.
	Bare bool
	// Contender: it leads the experience race and is close to the
	// target, surging or busting planets (standing.go); Pod: it flies
	// an escape pod.
	Contender, Pod bool
}

// Prey lists the traders seen at most maxAge days ago, by name.
func (w *World) Prey(maxAge int) []Prey {
	var out []Prey
	for _, name := range w.OthersByName() {
		s := w.Others[name]
		age := w.Age(s.Date)
		if age > maxAge {
			continue
		}
		p := Prey{Name: name, Sector: s.Sector, Fighters: s.Fighters, ShipType: s.ShipType, Age: age, Experience: -1}
		if g := w.Grudges[name]; g != nil && w.Age(g.Date) <= grudgeDays() {
			p.Grudge = g.Weight
		}
		if d, ok := w.Victims[name]; ok && w.Age(d) < knobs.K.HuntRest {
			p.Rested = true
		}
		if r, ok := w.Ranks[name]; ok && r.Experience != nil {
			p.Experience = *r.Experience
		} else if st := w.Standings[name]; w.fresh(st) {
			p.Experience = st.Experience
		}
		p.Contender, p.Pod = w.Contender(name), w.Pod(s.ShipType)
		out = append(out, p)
	}
	return out
}

// ShipClass is the catalogue's entry for a ship type as a sector
// display or the status shows it ("Murene Merchant Freighter" is a
// Merchant Freighter): the longest class name it contains, so a
// "Merchant Cruiser" never matches plain "Cruiser" entries first.
func (w *World) ShipClass(shipType string) (events.ShipSpec, bool) {
	var best events.ShipSpec
	for _, n := range sortedKeys(w.Ships) {
		s := w.Ships[n]
		if s.Class != "" && strings.Contains(shipType, s.Class) && len(s.Class) > len(best.Class) {
			best = s
		}
	}
	return best, best.Class != ""
}

// FedSpace says whether the Federation polices a sector: Sol and the
// sectors around it (1-10), and any sector shown in "The Federation"
// (the StarDock's, in the seeds measured). A ship left there overnight
// is towed out, and attacking there brings the Federation down on the
// attacker.
func (w *World) FedSpace(s int) bool {
	if s >= 1 && s <= 10 {
		return true
	}
	if sec := w.Sectors[s]; sec != nil && sec.Cluster == "The Federation" {
		return true
	}
	v := w.Scanned[s]
	return v != nil && v.Cluster == "The Federation"
}

// Mined says whether someone else's mines were seen in a sector, up
// close or from afar.
func (w *World) Mined(s int) bool {
	if sec := w.Sectors[s]; sec != nil && hostile(sec.Mines) {
		return true
	}
	if v := w.Scanned[s]; v != nil && hostile(v.Mines) {
		return true
	}
	return false
}

// MinesIn is the most hostile mines seen in a sector (display or scan).
func (w *World) MinesIn(s int) int {
	n := 0
	if sec := w.Sectors[s]; sec != nil && hostile(sec.Mines) {
		n = sec.Mines.Count
	}
	if v := w.Scanned[s]; v != nil && hostile(v.Mines) {
		n = max(n, v.Mines.Count)
	}
	return n
}

// Dare lets the rival into a sector it would otherwise keep out of for
// the guards seen there, for the rest of the day: a hunter that has
// judged it can beat them goes in after its quarry.
func (w *World) Dare(s int) {
	if w.Dared == nil {
		w.Dared = map[int]bool{}
	}
	w.Dared[s] = true
}

// combat folds in the result of the rival's own attack.
func (w *World) combat(c *events.Combat) {
	w.LastCombat = c
	if c.Port == "" {
		w.Fights.Attacks++
		w.Fights.FightersLost += c.Lost
	}
}
