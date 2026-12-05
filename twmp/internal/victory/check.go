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
}

// Event kinds.
const (
	Warn     = "warn"     // passed WarnAt of the target
	Complete = "complete" // met a target that must be held: the clock starts
	Won      = "won"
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
	Best   Progress
	Wealth int64
}

// Leader picks who finishes ahead on the end date: the highest share of
// any target that is on, then the most money, then the earliest in the
// order given (so the result doesn't depend on map order). ok is false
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
