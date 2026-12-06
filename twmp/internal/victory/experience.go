package victory

import "fmt"

// Experience is the most experience points.
const Experience Win = "experience"

// MaxExperience is the largest experience target: past it, a typo.
const MaxExperience = 10_000_000

// merchantExp is a solo merchant rival's experience by finish day
// (curveDays), measured as merchantGold was. 6,000 fell on day 25-28;
// 7,000 fell on day 26-27 once rivals haggled side trades for
// experience (medians 1.22k/1.86k/2.74k/3.74k/5.47k/7.76k).
var merchantExp = []float64{1_200, 1_850, 2_750, 3_750, 5_500, 8_000}

func init() { register(30, experience{}) }

type experience struct{}

func (experience) ID() Win         { return Experience }
func (experience) Label() string   { return "Most experience" }
func (experience) Unit() string    { return "Points" }
func (experience) Most() int64     { return MaxExperience }
func (experience) Params() []Param { return nil }

// Default follows merchant rivals, scaled by the turns a player has.
func (experience) Default(p Pace) Target {
	return Target{Win: Experience, Amount: roundTo(interp(p.Finish, merchantExp)*p.Scale, 50)}
}

func (experience) Check(Target) error { return nil }

func (experience) Measure(t Target, s Standing) Progress { return reached(t, s.Experience, t.Amount) }

func (experience) Describe(t Target) string { return Comma(t.Amount) + " experience points" }

func (experience) Warn(t Target, who string) string {
	return "Federation records show " + who + " closing in on " + Comma(t.Amount) + " experience points."
}

func (experience) Complete(t Target, who string) string {
	return fmt.Sprintf("Federation records show %s past %s experience points. If it lasts %s, %s wins.",
		who, Comma(t.Amount), days(t.Hold), who)
}
