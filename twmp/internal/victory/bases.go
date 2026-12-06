package victory

import (
	"fmt"
	"slices"
	"strconv"
)

// Bases is planet bases: owning planets with citadels of a level, held
// for days.
const Bases Win = "bases"

const (
	// MaxPlanets is the largest planet bases target: past it, a typo.
	MaxPlanets = 20
	// MaxLevel is 1.03d's top citadel.
	MaxLevel = 5
)

// baronBases is the planets and citadel level a baron rival has by a
// finish day (the first row at or past it): barons had 2 planets at
// level 2 citadels by day 20 and none finished by day 10 (December 2026
// seasons). A PLACEHOLDER.
var baronBases = []struct{ upTo, planets, level int }{
	{10, 1, 1}, // level 2 takes 8 days to build after the colonists
	{20, 2, 2},
	{30, 3, 2}, // level 2: a combat computer, so nobody can land
}

func init() { register(20, bases{}) }

type bases struct{}

func (bases) ID() Win       { return Bases }
func (bases) Label() string { return "Planet bases" }
func (bases) Unit() string  { return "Planets" }
func (bases) Most() int64   { return MaxPlanets }
func (bases) On() bool      { return true }

func (bases) Params() []Param {
	return []Param{{Key: "level", Name: "citadel level", Aria: "citadel level", Min: 1, Max: MaxLevel,
		Of: func(t *Target) *int { return &t.Level }}}
}

// Default follows baron rivals: bases need colonists and build days
// more than turns, so they don't scale with turns.
func (bases) Default(p Pace) Target {
	b := baronBases[len(baronBases)-1]
	for _, row := range baronBases {
		if p.Finish <= row.upTo {
			b = row
			break
		}
	}
	return Target{Win: Bases, Amount: int64(b.planets), Level: b.level, Hold: DefaultHold}
}

func (bases) Check(t Target) error {
	if t.Level < 1 || t.Level > MaxLevel {
		return fmt.Errorf("planet bases need a citadel level from 1 to %d", MaxLevel)
	}
	return nil
}

// Measure counts planets at the level. Lower citadels count in part, so
// the warning and the end date's share move as bases are built, not
// only at the end.
func (bases) Measure(t Target, s Standing) Progress {
	p := Progress{Win: t.Win}
	var parts []float64
	for _, lv := range s.Citadels {
		if lv >= t.Level {
			p.Value++
		}
		parts = append(parts, min(float64(lv)/float64(t.Level), 1))
	}
	slices.Sort(parts)
	slices.Reverse(parts)
	var sum float64
	for i, f := range parts {
		if int64(i) < t.Amount {
			sum += f
		}
	}
	p.Share = sum / float64(t.Amount)
	p.Met = p.Value >= t.Amount
	return p
}

func (bases) Describe(t Target) string {
	return plural(int(t.Amount), "planet") + " with level " + strconv.Itoa(t.Level) + " citadels"
}

func (bases) Warn(_ Target, who string) string {
	return "Long-range sensors report " + who + "'s fortifications nearing completion."
}

func (bases) Complete(t Target, who string) string {
	return fmt.Sprintf("Long-range sensors report %s's fortifications complete. If they stand %s, %s wins.",
		who, days(t.Hold), who)
}
