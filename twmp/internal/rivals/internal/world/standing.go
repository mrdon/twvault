package world

import (
	"slices"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/knobs"
)

// Other traders' standing in the game's rankings, which any player may
// list (docs/events.md, "rankings"): experience and alignment, never
// money. Kept from day to day, so a hunter sees a trend as a veteran
// reads it: experience soaring overnight while alignment collapses is
// a trader buying experience with planet busts (-40 alignment, +75
// experience each), the race's leader is whoever lists highest, and a
// kill pays the killer a quarter to a half of the victim's experience
// (measured, xpdesign study).

// Standing is a trader's latest listing and the one from an earlier
// day, for the trend.
type Standing struct {
	Experience int    `json:"experience"`
	Alignment  int    `json:"alignment"`
	Ship       string `json:"ship,omitempty"`
	Date       string `json:"date"`
	// The listing from the latest earlier day; PrevDate "" if none.
	PrevExperience int    `json:"prev_experience,omitempty"`
	PrevAlignment  int    `json:"prev_alignment,omitempty"`
	PrevDate       string `json:"prev_date,omitempty"`
	// Seen is the sector its ship was last seen in, when, kept after
	// the ship moved on or went to sleep in a citadel (out of every
	// sector display): its planet is likely near.
	Seen     int    `json:"seen,omitempty"`
	SeenDate string `json:"seen_date,omitempty"`
}

// sawAt notes where a trader's ship was seen.
func (w *World) sawAt(name string, sector int) {
	if w.Standings == nil {
		w.Standings = map[string]*Standing{}
	}
	s := w.Standings[name]
	if s == nil {
		s = &Standing{}
		w.Standings[name] = s
	}
	s.Seen, s.SeenDate = sector, dayKey(w)
}

// rank folds in a rankings listing by values.
func (w *World) rank(rk *events.Rankings) {
	if w.Standings == nil {
		w.Standings = map[string]*Standing{}
	}
	today := dayKey(w)
	for _, t := range rk.Traders {
		if t.Experience == nil || t.Alignment == nil || t.Name == "" || t.Name == w.Status.Trader {
			continue
		}
		s := w.Standings[t.Name]
		if s == nil {
			s = &Standing{}
			w.Standings[t.Name] = s
		}
		if s.Date != "" && s.Date != today {
			s.PrevExperience, s.PrevAlignment, s.PrevDate = s.Experience, s.Alignment, s.Date
		}
		s.Experience, s.Alignment, s.Ship, s.Date = *t.Experience, *t.Alignment, t.Ship, today
	}
}

// fresh says whether a standing is recent enough to act on.
func (w *World) fresh(s *Standing) bool { return s != nil && w.Age(s.Date) <= knobs.K.ThreatDays }

// Surge is the experience a trader gained between its two latest days'
// listings, 0 if unknown or none.
func (w *World) Surge(name string) int {
	s := w.Standings[name]
	if !w.fresh(s) || s.PrevDate == "" || w.Age(s.PrevDate) > knobs.K.ThreatDays+1 {
		return 0
	}
	return max(0, s.Experience-s.PrevExperience)
}

// Busting says whether a trader's listings show it buying experience
// with planet busts: alignment down by BustAlign or more while its
// experience rose.
func (w *World) Busting(name string) bool {
	s := w.Standings[name]
	if !w.fresh(s) || s.PrevDate == "" || w.Age(s.PrevDate) > knobs.K.ThreatDays+1 {
		return false
	}
	return s.PrevAlignment-s.Alignment >= knobs.K.BustAlign && s.Experience > s.PrevExperience
}

// Leader is the other trader listed with the most experience lately,
// "" if none is known; ties go to the name first in order.
func (w *World) Leader() (string, int) {
	names := make([]string, 0, len(w.Standings))
	for n := range w.Standings {
		names = append(names, n)
	}
	slices.Sort(names)
	best, top := "", -1
	for _, n := range names {
		if s := w.Standings[n]; w.fresh(s) && s.Experience > top {
			best, top = n, s.Experience
		}
	}
	return best, max(top, 0)
}

// Contender says whether a trader is a threat to win by experience as
// a veteran reads the rankings: it leads (or matches) the rival itself,
// and is close to the target (LeaderNear percent), surging, or busting
// planets. Without an experience win nobody is.
func (w *World) Contender(name string) bool {
	if knobs.K.LeaderHunt <= 0 || w.Wins.Experience <= 0 {
		return false
	}
	s := w.Standings[name]
	if !w.fresh(s) || s.Experience < w.Experience() {
		return false
	}
	if lead, _ := w.Leader(); lead != name && !w.Busting(name) {
		return false
	}
	near := s.Experience*100 >= w.Wins.Experience*knobs.K.LeaderNear
	return near || w.Surge(name) >= knobs.K.SurgeExp || w.Busting(name)
}

// Contenders lists the traders Contender names, by name.
func (w *World) Contenders() []string {
	var out []string
	for n := range w.Standings {
		if w.Contender(n) {
			out = append(out, n)
		}
	}
	slices.Sort(out)
	return out
}

// ExperienceOf is a trader's experience as last listed, -1 if unknown.
func (w *World) ExperienceOf(name string) int {
	if s := w.Standings[name]; s != nil {
		return s.Experience
	}
	return -1
}

// Table is how many other traders the rankings have listed, and
// whether any was listed on a day before today: the season is past
// its first day (goals/park.go).
func (w *World) Table() (others int, later bool) {
	for _, n := range sortedNames(w.Standings) {
		s := w.Standings[n]
		if s.Date == "" {
			continue // seen in a sector, never listed
		}
		others++
		later = later || s.PrevDate != "" || s.Date != dayKey(w)
	}
	return others, later
}

// ListedEvil is the first other trader, by name, the rankings lately
// listed evil: one that may come for a ship it finds; "" if none.
// Warships don't count: merchants fly StarMasters too.
func (w *World) ListedEvil() string {
	for _, n := range sortedNames(w.Standings) {
		if s := w.Standings[n]; s.Date != "" && w.fresh(s) && s.Alignment < 0 {
			return n
		}
	}
	return ""
}
