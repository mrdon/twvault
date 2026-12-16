package victory

import "time"

// Warnings: everyone is told when a player passes WarnAt of a target,
// once, until they fall below RearmAt (so hovering near the line doesn't
// repeat it).
const (
	WarnAt  = 0.75
	RearmAt = 0.5
)

// Progress is how far a player is toward one win.
type Progress struct {
	Win Win
	// Value is what the win counts: credits (Money), experience points
	// (Experience), planets at the citadel level (Bases), sectors
	// guarded (Area).
	Value int64
	// Share is the part of the target reached: 1 or more is reached.
	Share float64
	Met   bool
}

// Measure is a trader's progress toward t: nothing toward a win that
// isn't built.
func Measure(t Target, s Standing) Progress {
	c, ok := Lookup(t.Win)
	if !ok {
		return Progress{Win: t.Win}
	}
	return c.Measure(t, s)
}

// reached is progress toward t of value against need.
func reached(t Target, value, need int64) Progress {
	return Progress{Win: t.Win, Value: value, Share: float64(value) / float64(need), Met: value >= need}
}

// State is what a player's checks remember for one win between turns.
type State struct {
	Warned bool `json:"warned,omitempty"`
	// Since is the game day the target was first met in the current run
	// of checks that met it; nil when the last check didn't.
	Since *time.Time `json:"since,omitempty"`
	// For a win that tells of a surge (surger): Last is the value at
	// the last check, and Base the value at the last check before
	// BaseDay, the game day it was last checked on; Surged says a surge
	// was told that day.
	Last    int64      `json:"last,omitempty"`
	Base    int64      `json:"base,omitempty"`
	BaseDay *time.Time `json:"base_day,omitempty"`
	Surged  bool       `json:"surged,omitempty"`
	// Won says the trader's win of this target was told: a game played
	// on after its result tells of a later win once (AlsoWon), and the
	// winner's own win isn't told again.
	Won bool `json:"won,omitempty"`
}

// Event kinds.
const (
	Warn     = "warn"     // passed WarnAt of the target
	Complete = "complete" // met a target that must be held: the clock starts
	Won      = "won"
	Surge    = "surge" // rose by SurgeAt or more in one game day
)

// Event is something everyone is told: a warning, a target met that must
// now be held, or a win.
type Event struct {
	Kind   string
	Target Target
	Value  int64
}

// Step moves a player's state for one win on a check on day. A target
// with a Hold is won by two checks that met it at least Hold game days
// apart with no check between that didn't; days with no check (the
// player didn't play) don't break the run.
func Step(t Target, p Progress, st State, day time.Time) (State, *Event) {
	day = Day(day)
	var ev *Event
	if p.Met {
		if t.Hold == 0 {
			ev = &Event{Kind: Won, Target: t, Value: p.Value}
		} else if st.Since == nil {
			st.Since = &day
			ev = &Event{Kind: Complete, Target: t, Value: p.Value}
		} else if Nights(*st.Since, day) >= t.Hold {
			ev = &Event{Kind: Won, Target: t, Value: p.Value}
		}
	} else {
		st.Since = nil
	}
	switch {
	case p.Share < RearmAt:
		st.Warned = false
	case !st.Warned && p.Share >= WarnAt:
		st.Warned = true
		if ev == nil {
			ev = &Event{Kind: Warn, Target: t, Value: p.Value}
		}
	}
	return st, ev
}

// stepSurge tells of a rise of SurgeAt or more since the day began, at
// most once a game day. The day's rise counts from the last check
// before it, so the first turn of the day counts too; the first check
// a trader ever has (or one from before surges were told) only starts
// counting.
func stepSurge(s surger, t Target, p Progress, st State, day time.Time) (State, *Event) {
	day = Day(day)
	if st.BaseDay == nil || !st.BaseDay.Equal(day) {
		base := st.Last
		if st.BaseDay == nil {
			base = p.Value
		}
		st.Base, st.BaseDay, st.Surged = base, &day, false
	}
	st.Last = p.Value
	if st.Surged || p.Value-st.Base < s.SurgeAt(t) {
		return st, nil
	}
	st.Surged = true
	return st, &Event{Kind: Surge, Target: t, Value: p.Value}
}

// Check is a census of a trader: their progress toward each win that
// is on, the states to keep, and what everyone should be told. states
// may be nil or missing wins (a first check).
func Check(r Rules, s Standing, day time.Time, states map[Win]State) ([]Progress, map[Win]State, []Event) {
	out := map[Win]State{}
	var progress []Progress
	var evs []Event
	for _, t := range r.Targets {
		p := Measure(t, s)
		st, ev := Step(t, p, states[t.Win], day)
		if c, ok := Lookup(t.Win); ok {
			if sg, ok := c.(surger); ok {
				var sev *Event
				st, sev = stepSurge(sg, t, p, st, day)
				// A win says it all; otherwise the surge comes first,
				// as the news that leads to the rest.
				if sev != nil && (ev == nil || ev.Kind != Won) {
					evs = append(evs, *sev)
				}
			}
		}
		out[t.Win] = st
		progress = append(progress, p)
		if ev != nil {
			evs = append(evs, *ev)
		}
	}
	return progress, out, evs
}

// Score is a player's standing on the end date: their best share of a
// target, and their wealth to break a tie.
type Score struct {
	UserID string
	Rival  string // a rival's name; UserID is then empty
	Best   Progress
	Wealth int64
}

// Leader picks who finishes ahead on the end date: the highest share of
// any target that is on, then the most money, then the earliest in the
// order given (so the result doesn't depend on map order). Money breaks
// the tie even when the money win is off: two traders at 1.03d's
// experience cap have the same share, and money is what still tells
// them apart. ok is false
// when nobody has any progress.
func Leader(scores []Score) (Score, bool) {
	var best Score
	ok := false
	for _, s := range scores {
		if s.Best.Share <= 0 && s.Wealth <= 0 {
			continue
		}
		if !ok || s.Best.Share > best.Best.Share ||
			s.Best.Share == best.Best.Share && s.Wealth > best.Wealth {
			best, ok = s, true
		}
	}
	return best, ok
}
