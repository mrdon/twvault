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
// finish day (the first row at or past it), the 2-day hold included.
// Round 3 of the rival improvement loop (December 2026): barons that
// race the target build every planet at once, and won 3 at level 3 on
// day 21-23 solo, 22-26 beside two merchants (3 at level 3 reached on
// day 20). Round 3b: with 4 planets stacked in one sector they won 4
// at level 3 on day 22-23 solo, 23-27 beside two merchants; 3 at level
// 4 was reached on day 30, since level 4 takes about 10 days to build.
var baronBases = []struct{ upTo, planets, level int }{
	{10, 1, 1}, // level 2 takes 8 days to build after the colonists
	{14, 1, 2},
	{21, 2, 3}, // level 2: a combat computer, so nobody can land
	{25, 4, 3}, // level 3: a quasar cannon
	{30, 3, 4},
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

func (bases) Reached(t Target, p Progress) string {
	return strconv.FormatInt(p.Value, 10) + " of " + plural(int(t.Amount), "planet") + " with level " +
		strconv.Itoa(t.Level) + " citadels"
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
