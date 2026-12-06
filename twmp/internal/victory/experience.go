package victory

import "fmt"

// Experience is the most experience points.
const Experience Win = "experience"

// MaxExperience is the largest experience target: past it, a typo.
const MaxExperience = 10_000_000

// merchantExp is the experience a solo merchant rival can reach by
// finish day (curveDays). 1.03d sells experience: a planet bust (a
// Genesis torpedo and an Atomic Detonator, 40,000 credits) gives 75
// points, about 533 credits each. So a trader reaches target T once
// its experience plus its riches/549 reach T, and the curve follows
// money: solo medians of experience + riches/549 were 2.8k/4.5k/7.4k/
// 11.2k/19k/32k, less about a day of busting. 8,000 fell on day 12
// once rivals bought it (December 2026).
var merchantExp = []float64{2_700, 4_300, 7_000, 10_500, 18_000, 30_000}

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
