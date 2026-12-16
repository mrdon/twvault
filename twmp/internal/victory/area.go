package victory

import (
	"fmt"
	"math"

	"github.com/mrdon/twvault/internal/tw103d/census"
)

// Area is area of control: the trader's own fighters, at least so many
// in each, in a percent of all sectors, held for days.
const Area Win = "area"

const (
	// MaxPercent is the largest area target.
	MaxPercent = 100
	// MaxGuard is fighters a sector: more than 1.03d's largest ship
	// carries, so a typo.
	MaxGuard = 100_000
)

// The intent is that an unhindered rival of the warlord persona guards
// areaCurve's percent of the sectors, areaFighters in each, by the
// finish day (curveDays). A solo warlord's measured medians
// (calibration round 1, December 2026) are 4/10/17/27/47% at days
// 5-21; a realm grows slowly at first, so a straight line from day 30
// was too hard for short games. Round 3 (December 2026): warlords
// that claim at 50, refill first and thicken where hunted won 65%
// alone on day 26-27 in every seed, so the curve was scaled to 70%.
// Round 4: 70% was won on day 27 (medians 6/13/24/37/58/84% at days
// 5-30); 75% was reached on day 27-29, so the curve is scaled to 75%.
var areaCurve = []float64{5, 11, 20, 31, 53, 75}

const (
	areaMinPercent = 5
	areaFighters   = 50
)

func init() { register(40, area{}) }

type area struct{}

func (area) ID() Win       { return Area }
func (area) Label() string { return "Area of control" }
func (area) Unit() string  { return "% of sectors" }
func (area) Most() int64   { return MaxPercent }
func (area) On() bool      { return true }

func (area) Params() []Param {
	return []Param{{Key: "fighters", Name: "fighters", Aria: "fighters each", Min: 1,
		Of: func(t *Target) *int { return &t.Fighters }}}
}

// Default: fighters are bought with money, but the placeholder doesn't
// scale with turns yet.
func (area) Default(p Pace) Target {
	return Target{Win: Area, Amount: max(int64(math.Round(interp(p.Finish, areaCurve))), areaMinPercent),
		Fighters: areaFighters, Hold: DefaultHold}
}

func (area) Check(t Target) error {
	if t.Fighters < 1 || t.Fighters > MaxGuard {
		return fmt.Errorf("area of control needs from 1 to %d fighters a sector", MaxGuard)
	}
	return nil
}

// Measure counts sectors with enough fighters. Sectors short of them
// count for nothing: the share is of the sectors needed, so the
// warning means most of them.
func (area) Measure(t Target, s Standing) Progress {
	return reached(t, s.Guarded(t.Fighters), areaNeed(t.Amount, s.Sectors))
}

// areaNeed is the sectors that make pct percent of a universe of
// sectors: at least one.
func areaNeed(pct int64, sectors int) int64 {
	if sectors <= 0 {
		sectors = census.Sectors
	}
	return max(int64(math.Ceil(float64(pct)*float64(sectors)/100)), 1)
}

// Reached is in sectors and in percent: the target is a percent, and
// the sectors say how many more to guard.
func (area) Reached(t Target, p Progress) string {
	need := areaNeed(t.Amount, census.Sectors)
	return fmt.Sprintf("%s of %s sectors (%d%% of %d%%), at least %s fighters in each", Comma(p.Value), Comma(need),
		p.Value*100/census.Sectors, t.Amount, Comma(int64(t.Fighters)))
}

func (area) Describe(t Target) string {
	return fmt.Sprintf("fighters in %d%% of sectors, at least %s in each", t.Amount, Comma(int64(t.Fighters)))
}

func (area) Warn(_ Target, who string) string {
	return "Fleet observers report " + who + "'s fighters spreading across much of the galaxy."
}

func (area) Complete(t Target, who string) string {
	return fmt.Sprintf("Fleet observers report %s's fighters guarding %d%% of the galaxy. If they hold %s, %s wins.",
		who, t.Amount, days(t.Hold), who)
}
