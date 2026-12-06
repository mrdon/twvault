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
// areaPercent of the sectors, areaFighters in each, by day 30; shorter
// games scale the percent down with the finish day, never below
// areaMinPercent. Measured (December 2026, rivals' bots.md): a warlord
// alone holds 69-75% by day 30 (65% about day 27), and about 50%
// beside two merchants, whose turns and tolls slow it down.
const (
	areaPercent    = 65
	areaMinPercent = 5
	areaFighters   = 50
)

func init() { register(40, area{}) }

type area struct{}

func (area) ID() Win       { return Area }
func (area) Label() string { return "Area of control" }
func (area) Unit() string  { return "% of sectors" }
func (area) Most() int64   { return MaxPercent }

func (area) Params() []Param {
	return []Param{{Key: "fighters", Name: "fighters", Aria: "fighters each", Min: 1,
		Of: func(t *Target) *int { return &t.Fighters }}}
}

// Default: fighters are bought with money, but the placeholder doesn't
// scale with turns yet.
func (area) Default(p Pace) Target {
	return Target{Win: Area, Amount: max(int64(math.Round(areaPercent*float64(p.Finish)/FinishDay)), areaMinPercent),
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
