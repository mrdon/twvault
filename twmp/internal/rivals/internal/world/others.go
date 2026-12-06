package world

import (
	"slices"
	"strings"
	"time"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/knobs"
)

// Other traders, as the rival has seen them: where their ships were,
// with what, and who has hurt it. A ship stays where its trader quit
// until the trader plays again, so a sighting from today or yesterday
// is where a hunter will likely find it (bot-playbook.md).

// Sighting is where another trader's ship was last seen.
type Sighting struct {
	Sector   int    `json:"sector"`
	Date     string `json:"date"` // the game day, as dayKey writes it
	Fighters int    `json:"fighters"`
	ShipType string `json:"ship_type,omitempty"`
}

// Guard is someone else's fighters guarding a sector.
type Guard struct {
	Owner string `json:"owner"`
	Count int    `json:"count"`
	// Mode is the fighters' mode as shown: a toll is a cost to weigh,
	// not a wall (tolls.go).
	Mode string `json:"mode,omitempty"`
}

// Grudge is what a trader has done to the rival.
type Grudge struct {
	Weight int    `json:"weight"`
	Date   string `json:"date"` // the latest offence
}

// Today's fighting, for the day's report.
type Fights struct {
	Kills    int    // ships the rival destroyed
	Loot     int64  // credits found in them
	KilledBy string // who destroyed the rival's ship, if a trader did
	// What hunting cost: attacks on ships, fighters lost in them,
	// fighters bought, and turns spent hunting (goals/hunt.go).
	Attacks, FightersLost, Bought, HuntTurns int
	// Stacks is the toll stacks the rival chose to destroy today
	// (brain/breach.go), which a hunter caps.
	Stacks int
}

func dayKey(w *World) string { return w.Date.Format(time.DateOnly) }

// see notes the traders a sector display (or a scan's) shows, and
// forgets those it said were here and no longer are.
func (w *World) see(v *events.SectorView) {
	if w.Others == nil {
		w.Others = map[string]*Sighting{}
	}
	here := map[string]bool{}
	for _, t := range v.Traders {
		if t.Kind != "" || t.Name == "" || t.Name == w.Status.Trader {
			continue // the Ferrengi and aliens are no one's quarry here
		}
		here[t.Name] = true
		w.sawAt(t.Name, v.Sector)
		s := &Sighting{Sector: v.Sector, Date: dayKey(w), ShipType: t.ShipType}
		if t.Fighters != nil {
			s.Fighters = *t.Fighters
			w.noteArmed(t.Name, s.Fighters)
		}
		w.Others[t.Name] = s
	}
	for name, s := range w.Others {
		if s.Sector == v.Sector && !here[name] {
			delete(w.Others, name)
		}
	}
	if f := v.Fighters; hostile(f) {
		if w.Guards == nil {
			w.Guards = map[int]Guard{}
		}
		w.Guards[v.Sector] = Guard{Owner: f.Owner, Count: f.Count, Mode: f.Mode}
	} else {
		delete(w.Guards, v.Sector)
	}
}

// fight folds in a notice about fighting: an offence against the
// rival, or a ship it destroyed.
func (w *World) fight(n *events.Notice) {
	weight := map[string]int{"fighters_destroyed": 1, "ship_destroyed": 3, "planet_invaded": 3}[n.Kind]
	switch {
	case n.Kind == "destroyed_ship":
		w.Fights.Kills++
		if n.Who != "" {
			if w.Victims == nil {
				w.Victims = map[string]string{}
			}
			w.Victims[n.Who] = dayKey(w)
		}
		if n.Count != nil {
			w.Fights.Loot += int64(*n.Count)
		}
	case weight > 0 && n.Who != "" && !strings.Contains(n.Who, "Ferrengi"):
		w.Offended(n.Who, weight)
		if n.Kind == "ship_destroyed" {
			w.Fights.KilledBy = n.Who
		}
	}
}

// Offended holds a grudge of weight against who, dated today: an
// attack the game reported, or one the rival found for itself (a
// planet of its claimed while it was away, goals/estate.go).
func (w *World) Offended(who string, weight int) {
	if w.Grudges == nil {
		w.Grudges = map[string]*Grudge{}
	}
	g := w.Grudges[who]
	if g == nil {
		g = &Grudge{}
		w.Grudges[who] = g
	}
	g.Weight += weight
	g.Date = dayKey(w)
}

// news notes who the public news says destroyed something or invaded
// a planet: every trader reads the same Daily Journal at login, so a
// hunter's kill warns everyone who logs in after it, not just traders
// who met it.
func (w *World) news(n *events.News) {
	if n.Kind != "destroyed" && n.Kind != "invaded" || n.Who == "" || strings.Contains(n.Who, "Ferrengi") {
		return
	}
	if w.Killers == nil {
		w.Killers = map[string]string{}
	}
	w.Killers[n.Who] = dayKey(w)
}

// Age is the days since a date dayKey wrote, or a large number if it
// can't be read.
func (w *World) Age(date string) int {
	if date == "" {
		return 1 << 20
	}
	n, ok := w.daysSince(date)
	if !ok {
		return 1 << 20
	}
	return n
}

// daysSince counts calendar days from a date dayKey wrote to today's.
// Both sides are dates, not instants: w.Date carries the wall-clock
// time and zone of the session, and subtracting a UTC midnight from it
// made a sighting from today a day old whenever the local evening was
// already tomorrow in UTC (after 17:00 in MST), so hunters with
// HuntAge 0 found no prey.
func (w *World) daysSince(date string) (int, bool) {
	t, err := time.Parse(time.DateOnly, date)
	if err != nil {
		return 0, false
	}
	today, err := time.Parse(time.DateOnly, dayKey(w))
	if err != nil {
		return 0, false
	}
	return int(today.Sub(t).Hours() / 24), true
}

// OthersByName lists the traders seen, by name.
func (w *World) OthersByName() []string {
	var out []string
	for n := range w.Others {
		out = append(out, n)
	}
	slices.Sort(out)
	return out
}

// Threat is the most fighters seen aboard another trader's ship lately,
// or ever for one that has hurt the rival and not been forgiven: what
// a hunter could bring against it.
func (w *World) Threat() int {
	most := 0
	for _, name := range w.OthersByName() {
		s := w.Others[name]
		g := w.Grudges[name]
		if w.Age(s.Date) <= knobs.K.ThreatDays || g != nil && w.Age(g.Date) <= knobs.K.GrudgeDays {
			most = max(most, s.Fighters)
		}
	}
	return most
}

// Wronged says whether someone has hurt the rival lately.
func (w *World) Wronged() bool {
	for _, g := range w.Grudges {
		if w.Age(g.Date) <= grudgeDays() {
			return true
		}
	}
	return false
}

// Fighters is the fighters aboard, 0 if unknown.
func (w *World) Fighters() int {
	if w.Status.Fighters == nil {
		return 0
	}
	return *w.Status.Fighters
}

// Shields is the shields aboard, 0 if unknown.
func (w *World) Shields() int {
	if w.Status.Shields == nil {
		return 0
	}
	return *w.Status.Shields
}

func grudgeDays() int { return knobs.K.GrudgeDays }
