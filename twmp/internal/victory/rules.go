// Package victory is how a TW Kelvin game is won (docs/victories.md),
// all of it: the wins (one file each: money.go, bases.go,
// experience.go, area.go, behind the Condition interface), the rules a
// creator picks and their form, a trader's Standing at a census of the
// game's files (internal/tw103d/census), Check, which turns it into
// progress, warnings and wins, and the Referee, which takes the census
// when turns shows it a game, keeps score in the database, ends a won
// game and settles one past its end date.
//
// The rest of twmp sees a small surface: Rules (a universe's stored
// rules), Start (the referee, for turns), FormFor and ParseForm (the
// new-game form), SummaryOf (the game page), Bulletins (What
// happened), MineOf (a member's own progress, for the game page).
// Standings see everything in the files, so they decide wins and show
// a member only their own progress, never anyone else's.
package victory

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"time"
)

// Lengths are the game lengths a creator may pick, in days.
var Lengths = []int{5, 7, 10, 14, 21, 30, 60}

// DefaultLength is the length the form starts on.
const DefaultLength = 30

// Rules are what a creator chose: how long the game lasts and the wins
// that are on, each with its target. Stored as the universe's victory
// column.
type Rules struct {
	// Days is the game's length in days played (DaysUp): a day nobody
	// plays doesn't count. The targets are sized for it.
	Days int `json:"days"`
	// Endless: the Time win is off (Timed). The game has no end and
	// runs until someone wins; Days still sizes the targets. Stored as
	// it was when the form called it "No end date", so games from then
	// map as they are: an end date is Time on, none is Time off.
	Endless bool     `json:"endless,omitempty"`
	Targets []Target `json:"targets"`
}

// DaysUp is SQL saying whether universe alias's game has played its
// length and its last day has ended (migration 00041), as of now (a
// timestamptz expression). A game day is one a member played on, so a
// game nobody plays waits; one whose day ends when all are done ends
// that day as its date moves on or its deadline passes.
func DaysUp(alias, now string) string {
	a := alias + "."
	return `coalesce(NOT coalesce((` + a + `victory->>'endless')::boolean, false)
		AND ` + a + `days_played > 0 AND ` + a + `days_played >= (` + a + `victory->>'days')::int
		AND CASE WHEN ` + a + `day_ends = 'all_done'
			THEN ` + a + `game_day > ` + a + `last_day OR ` + now + ` >= ` + a + `day_started_at + make_interval(hours => ` + a + `day_hours)
			ELSE ` + now + ` >= ` + a + `last_day_ends END, false)`
}

// DayNumber is the game's day number for a game that has played daysPlayed
// days, the last on lastDay, when its date is today: today counts once
// a call on it is saved, so a new date is the next day.
func DayNumber(daysPlayed int, lastDay *time.Time, today time.Time) int {
	if lastDay == nil || calendarDay(today).After(calendarDay(*lastDay)) {
		return daysPlayed + 1
	}
	return max(daysPlayed, 1)
}

// DayText says which day of the game day is: "Day 11 of 30", the last
// day, or just the day in a game without an end.
func (r Rules) DayText(day int) string {
	switch {
	case r.Endless:
		return fmt.Sprintf("Day %d, no end date: play until someone wins.", day)
	case day >= r.Days:
		return fmt.Sprintf("Day %d of %d: the last day. Days count only when someone plays.", min(day, r.Days), r.Days)
	}
	return fmt.Sprintf("Day %d of %d. Days count only when someone plays.", day, r.Days)
}

// calendarDay is t's date on its own clock: a game's date is the
// host's (game.GameNow), a database date midnight UTC.
func calendarDay(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// Target is one win that is on, with every parameter the creator may
// tune. A win with a parameter none has yet adds a field here; the
// rules are stored as JSON, so that needs no migration.
type Target struct {
	Win Win `json:"win"`
	// Amount is the target's number, in the win's Unit.
	Amount int64 `json:"amount"`
	// Level is the citadel level each planet needs (Bases).
	Level int `json:"level,omitempty"`
	// Fighters is the fighters each guarded sector needs (Area).
	Fighters int `json:"fighters,omitempty"`
	// Hold is the game days the target must be held for, 0 for a win
	// the moment it is reached.
	Hold int `json:"hold,omitempty"`
}

// Timed says the Time win is on: when the game's last day ends, the
// highest score wins (score.go).
func (r Rules) Timed() bool { return !r.Endless }

// Target returns the rules' target for w, if that win is on.
func (r Rules) Target(w Win) (Target, bool) {
	for _, t := range r.Targets {
		if t.Win == w {
			return t, true
		}
	}
	return Target{}, false
}

// Only is the rules with just w's target (none if it is off).
func (r Rules) Only(w Win) Rules {
	out := Rules{Days: r.Days, Endless: r.Endless}
	if t, ok := r.Target(w); ok {
		out.Targets = []Target{t}
	}
	return out
}

// Without is the rules with w's target left out.
func (r Rules) Without(w Win) Rules {
	out := Rules{Days: r.Days, Endless: r.Endless}
	for _, t := range r.Targets {
		if t.Win != w {
			out.Targets = append(out.Targets, t)
		}
	}
	return out
}

// Check validates the rules.
func (r *Rules) Check() error {
	if !slices.Contains(Lengths, r.Days) {
		return errors.New("choose how long the game lasts")
	}
	if len(r.Targets) == 0 && !r.Timed() {
		return errors.New("choose at least one way to win")
	}
	seen := map[Win]bool{}
	for _, t := range r.Targets {
		if seen[t.Win] {
			return fmt.Errorf("%s is on twice", t.Win.Label())
		}
		seen[t.Win] = true
		c, ok := Lookup(t.Win)
		if !ok {
			return fmt.Errorf("unknown win %q", t.Win)
		}
		if err := c.Check(t); err != nil {
			return err
		}
		if t.Amount < 1 || t.Amount > c.Most() {
			return fmt.Errorf("%s needs a target from 1 to %d", c.Label(), c.Most())
		}
		if t.Hold < 0 || t.Hold > r.Days {
			return fmt.Errorf("%s can't be held longer than the game", c.Label())
		}
	}
	return nil
}

// Defaults: the pace is set by rivals. Every win should be as valid as
// the others, so each target is what the matching rival persona reaches
// unhindered by its finish day: the game's last day, or day 30 in longer
// games (FinishDay), so an unhindered rival wins in about a month and a
// human has that pace to beat, or rivals to slow down. Each win's file
// holds its numbers, all PLACEHOLDERS to calibrate from 30-day rival
// seasons (TestSeason in twmp/internal/rivals, TWMP_RIVALS_DAYS=30; the
// season-style victory test reads its streams).

// curveDays are the finish days the rival seasons measured.
var curveDays = []int{5, 7, 10, 14, 21, 30}

const (
	// FinishDay is the day an unhindered rival should reach a target in
	// games as long as it or longer.
	FinishDay   = 30
	seasonTurns = 250 // turns a day in the seasons measured
	// DefaultHold is the days a target that must be held is held by
	// default.
	DefaultHold = 2
)

// Pace is what a default target scales with.
type Pace struct {
	Days int // the game's length
	// Finish is the day an unhindered rival should reach the target.
	Finish int
	// Scale is the turns a player has a day, against the seasons'.
	Scale float64
}

// Defaults are the rules a new game starts from for a game of days at
// turnsPerDay: the wins that start on (Condition.On), each at its
// default, at the one difficulty there is: rivals win in about a
// month. A difficulty setting would scale these numbers. A win that
// starts off is left out, as when a creator switches it off.
func Defaults(days, turnsPerDay int) Rules {
	all := Suggested(days, turnsPerDay)
	r := Rules{Days: days}
	for _, t := range all.Targets {
		if c, _ := Lookup(t.Win); c.On() {
			r.Targets = append(r.Targets, t)
		}
	}
	return r
}

// Suggested is every win at its default, on or off: what the form
// fills in, so a win that starts off is ready to switch on.
func Suggested(days, turnsPerDay int) Rules {
	if turnsPerDay <= 0 {
		turnsPerDay = seasonTurns
	}
	p := Pace{Days: days, Finish: min(days, FinishDay), Scale: float64(turnsPerDay) / seasonTurns}
	r := Rules{Days: days}
	for _, w := range Wins {
		c, _ := Lookup(w)
		r.Targets = append(r.Targets, c.Default(p))
	}
	return r
}

// UnmarshalJSON reads stored rules. A target past what its win allows
// now (Condition.Most) is read as the most it allows: experience was
// allowed to 10,000,000 before 1.03d's cap of 32,000 was measured, and
// a target above the cap could never be met. Reading it as the cap
// keeps such a game winnable, and the page shows the target judged.
func (r *Rules) UnmarshalJSON(b []byte) error {
	type stored Rules // without this method
	if err := json.Unmarshal(b, (*stored)(r)); err != nil {
		return err
	}
	for i, t := range r.Targets {
		if c, ok := Lookup(t.Win); ok {
			r.Targets[i].Amount = min(t.Amount, c.Most())
		}
	}
	return nil
}

// interp reads a curve at days, straight between the measured days and
// flat past either end.
func interp(days int, ys []float64) float64 {
	if days <= curveDays[0] {
		return ys[0]
	}
	for i := 1; i < len(curveDays); i++ {
		if days <= curveDays[i] {
			d0, d1 := float64(curveDays[i-1]), float64(curveDays[i])
			f := (float64(days) - d0) / (d1 - d0)
			return ys[i-1] + f*(ys[i]-ys[i-1])
		}
	}
	return ys[len(ys)-1]
}

func roundTo(v float64, step int64) int64 {
	n := int64(math.Round(v/float64(step))) * step
	return max(n, step)
}
