// Package victory is how a TW Kelvin game is won (docs/victories.md):
// the rules a creator picks, a trader's Standing at a census of the
// game's files (internal/tw103d/census), and Check, which turns it into
// progress, warnings and wins. It is pure: storage and timing are the
// referee's (victory/referee). Standings see everything in the files,
// so they decide wins only and are never shown to players or rivals.
package victory

import (
	"errors"
	"fmt"
	"math"
	"slices"
)

// Win is a way to win.
type Win string

const (
	Money      Win = "money"
	Bases      Win = "bases"
	Experience Win = "experience"
	Area       Win = "area"
)

// Wins are the wins built so far, in the order pages list them.
var Wins = []Win{Money, Bases, Experience, Area}

// Label is the win's name as players see it.
func (w Win) Label() string {
	switch w {
	case Money:
		return "Most money"
	case Bases:
		return "Planet bases"
	case Experience:
		return "Most experience"
	case Area:
		return "Area of control"
	}
	return string(w)
}

// Lengths are the game lengths a creator may pick, in days.
var Lengths = []int{5, 7, 10, 14, 21, 30, 60}

// DefaultLength is the length the form starts on.
const DefaultLength = 30

// Rules are what a creator chose: how long the game lasts and the wins
// that are on, each with its target. Stored as the universe's victory
// column.
type Rules struct {
	Days    int      `json:"days"`
	Targets []Target `json:"targets"`
}

// Target is one win that is on, with every parameter the creator may
// tune. Wins to come (Capitals) add their own fields here; the rules
// are stored as JSON, so that needs no migration.
type Target struct {
	Win Win `json:"win"`
	// Amount is credits (Money), experience points (Experience),
	// planets (Bases), or the percent of all sectors to guard (Area).
	Amount int64 `json:"amount"`
	// Level is the citadel level each planet needs (Bases).
	Level int `json:"level,omitempty"`
	// Fighters is the fighters each guarded sector needs (Area).
	Fighters int `json:"fighters,omitempty"`
	// Hold is the game days the target must be held for, 0 for a win
	// the moment it is reached.
	Hold int `json:"hold,omitempty"`
}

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
	out := Rules{Days: r.Days}
	if t, ok := r.Target(w); ok {
		out.Targets = []Target{t}
	}
	return out
}

// Without is the rules with w's target left out.
func (r Rules) Without(w Win) Rules {
	out := Rules{Days: r.Days}
	for _, t := range r.Targets {
		if t.Win != w {
			out.Targets = append(out.Targets, t)
		}
	}
	return out
}

// Limits on what a creator may type: past these a target is a typo.
const (
	MaxMoney      = 1_000_000_000
	MaxExperience = 10_000_000
	MaxPlanets    = 20
	MaxLevel      = 5 // 1.03d's top citadel
	MaxPercent    = 100
	// MaxGuard is fighters a sector: more than 1.03d's largest ship
	// carries, so a typo.
	MaxGuard = 100_000
)

// Check validates the rules.
func (r *Rules) Check() error {
	if !slices.Contains(Lengths, r.Days) {
		return errors.New("choose how long the game lasts")
	}
	if len(r.Targets) == 0 {
		return errors.New("choose at least one way to win")
	}
	seen := map[Win]bool{}
	for _, t := range r.Targets {
		if seen[t.Win] {
			return fmt.Errorf("%s is on twice", t.Win.Label())
		}
		seen[t.Win] = true
		var max int64
		switch t.Win {
		case Money:
			max = MaxMoney
		case Experience:
			max = MaxExperience
		case Bases:
			max = MaxPlanets
			if t.Level < 1 || t.Level > MaxLevel {
				return fmt.Errorf("planet bases need a citadel level from 1 to %d", MaxLevel)
			}
		case Area:
			max = MaxPercent
			if t.Fighters < 1 || t.Fighters > MaxGuard {
				return fmt.Errorf("area of control needs from 1 to %d fighters a sector", MaxGuard)
			}
		default:
			return fmt.Errorf("unknown win %q", t.Win)
		}
		if t.Amount < 1 || t.Amount > max {
			return fmt.Errorf("%s needs a target from 1 to %d", t.Win.Label(), max)
		}
		if t.Hold < 0 || t.Hold > r.Days {
			return fmt.Errorf("%s can't be held longer than the game", t.Win.Label())
		}
	}
	return nil
}

// Defaults: the pace is set by rivals. Every win should be as valid as
// the others, so each target is what the matching rival persona reaches
// unhindered by its finish day: the game's last day, or day 30 in longer
// games (FinishDay), so an unhindered rival wins in about a month and a
// human has that pace to beat, or rivals to slow down. Money and
// experience follow merchant rivals, planet bases baron rivals.
//
// PLACEHOLDERS, to calibrate from 30-day rival seasons (TestSeason in
// twmp/internal/rivals, TWMP_RIVALS_DAYS=30; the season-style victory
// test reads its streams). Days 5-21 are the medians of merchant
// rivals' wealth (credits, bank and treasuries) and experience over
// ~600 rival-days of 250-turn seasons, December 2026; day 30 is
// extrapolated. Bases: barons had 2 planets at level 2 citadels by
// day 20 and none finished by day 10.
//
// Area of control is a pure placeholder: no rival persona spreads
// fighters yet (pirates and raiders deploy them only to guard where
// they park), so nothing measured it. The intent is that an unhindered
// raider-type rival guards areaPercent of the sectors, areaFighters in
// each, by day 30; shorter games scale the percent down with the
// finish day, never below areaMinPercent.
var (
	curveDays    = []int{5, 7, 10, 14, 21, 30}
	merchantGold = []float64{873_000, 1_128_000, 1_406_000, 1_593_000, 1_813_000, 2_000_000}
	merchantExp  = []float64{1_087, 1_502, 2_065, 2_734, 4_175, 6_000}
)

// baronBases is the planets and citadel level a baron rival has by a
// finish day (the first row at or past it).
var baronBases = []struct{ upTo, planets, level int }{
	{10, 1, 1}, // level 2 takes 8 days to build after the colonists
	{20, 2, 2},
	{30, 3, 2}, // level 2: a combat computer, so nobody can land
}

const (
	// FinishDay is the day an unhindered rival should reach a target in
	// games as long as it or longer.
	FinishDay   = 30
	seasonTurns = 250 // turns a day in the seasons above
	// DefaultHold is the days planet bases and area of control must
	// be held.
	DefaultHold = 2

	areaPercent    = 20
	areaMinPercent = 5
	areaFighters   = 50
)

// Defaults are the targets the form starts from for a game of days at
// turnsPerDay, at the one difficulty there is: rivals win in about a
// month. A difficulty setting would scale these numbers. Money and
// experience scale with the turns a player has; bases need colonists
// and build days more than turns, and area of control fighters, bought
// with money, though its placeholder doesn't scale with turns yet.
func Defaults(days, turnsPerDay int) Rules {
	if turnsPerDay <= 0 {
		turnsPerDay = seasonTurns
	}
	finish := min(days, FinishDay)
	scale := float64(turnsPerDay) / seasonTurns
	money := roundTo(interp(finish, merchantGold)*scale, 50_000)
	exp := roundTo(interp(finish, merchantExp)*scale, 50)
	b := baronBases[len(baronBases)-1]
	for _, row := range baronBases {
		if finish <= row.upTo {
			b = row
			break
		}
	}
	return Rules{Days: days, Targets: []Target{
		{Win: Money, Amount: money},
		{Win: Bases, Amount: int64(b.planets), Level: b.level, Hold: DefaultHold},
		{Win: Experience, Amount: exp},
		{Win: Area, Amount: max(int64(math.Round(areaPercent*float64(finish)/FinishDay)), areaMinPercent),
			Fighters: areaFighters, Hold: DefaultHold},
	}}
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
