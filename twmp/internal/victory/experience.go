package victory

import "fmt"

// Experience is the most experience points: the trader's win by
// default (money starts off: money.go).
const Experience Win = "experience"

// MaxExperience is 1.03d's cap, so the largest experience target.
// Measured on the emulator (December 2026): a gain that would take a
// trader past 32,000 is dropped whole, so experience stops at or just
// under it. The record is a word the game reads as signed: one of
// 32,768 or more (only an editor writes it) is reset to 0 by the next
// gain (StandingOf).
const MaxExperience = 32_000

const (
	// expHold is the days an experience target is held by default. A
	// kill takes 10% of the victim's experience, so above killProof
	// one kill breaks the hold of even a leader at the cap: a day is
	// enough to answer it, and more only waits.
	expHold = 1
	// killProof is what a leader at the cap keeps after a kill. A held
	// target at or under it can be kept through one, which the form
	// notes.
	killProof = MaxExperience * 9 / 10
	// expDefaultMost is the most a default target asks, at any turns a
	// day: room under the cap, as a bust that would pass it is lost.
	expDefaultMost = 30_000
	// expSurgeMin is the least rise in a day that is told: ordinary
	// trading earns about a point a turn (two on a great haggle), so a
	// day of trading stays under it at up to about 500 turns.
	expSurgeMin = 1_000
)

// merchantExp is the experience a solo merchant rival can reach by
// finish day (curveDays). 1.03d sells experience: a planet bust (a
// Genesis torpedo and an Atomic Detonator, 40,000 credits) gives 75
// points, about 533 credits each. So a trader reaches target T once
// its experience plus its riches/549 reach T, and the curve follows
// money: solo medians of experience + riches/549 were 2.8k/4.5k/7.4k/
// 11.2k/19k/32k without busting. Busting costs turns (about 2.5 a
// bust) that would have traded: merchants converting in time held
// 23-27k by day 30, a mean of 26k (round 2, December 2026), so the
// curve is the money curve scaled to 26k. 8,000 fell on day 12 once
// rivals bought it.
var merchantExp = []float64{2_350, 3_750, 6_050, 9_100, 15_600, 26_000}

func init() { register(30, experience{}) }

type experience struct{}

func (experience) ID() Win         { return Experience }
func (experience) Label() string   { return "Most experience" }
func (experience) Unit() string    { return "Points" }
func (experience) Most() int64     { return MaxExperience }
func (experience) On() bool        { return true }
func (experience) Params() []Param { return nil }

// Default follows merchant rivals, scaled by the turns a player has,
// held a day.
func (experience) Default(p Pace) Target {
	n := min(roundTo(interp(p.Finish, merchantExp)*p.Scale, 50), expDefaultMost)
	return Target{Win: Experience, Amount: n, Hold: expHold}
}

func (experience) Check(Target) error { return nil }

func (experience) Measure(t Target, s Standing) Progress { return reached(t, s.Experience, t.Amount) }

func (experience) Reached(t Target, p Progress) string {
	return Comma(p.Value) + " of " + Comma(t.Amount) + " experience points"
}

func (experience) Describe(t Target) string { return Comma(t.Amount) + " experience points" }

func (experience) Warn(t Target, who string) string {
	return "Federation records show " + who + " closing in on " + Comma(t.Amount) + " experience points."
}

func (experience) Complete(t Target, who string) string {
	return fmt.Sprintf("Federation records show %s past %s experience points. If it lasts %s, %s wins.",
		who, Comma(t.Amount), days(t.Hold), who)
}

// SurgeAt is a tenth of the target, and never under expSurgeMin. At
// the 30-day default that is 3,000 points: 40 planet busts, 1,600,000
// credits, far past a day of trading. Experience is public in the
// game's rankings, so the bulletin tells nothing the game hides, only
// sooner: whoever buys their way to the target is told of in time to
// hunt them.
func (experience) SurgeAt(t Target) int64 { return max(t.Amount/10, expSurgeMin) }

func (experience) Surge(_ Target, who string) string {
	return "Federation records show " + who + "'s experience soaring."
}

// Note is for a held target a leader can keep through a kill.
func (experience) Note(t Target) string {
	if t.Hold == 0 || t.Amount > killProof {
		return ""
	}
	return "At " + Comma(killProof) + " or less, a leader can keep this through a kill."
}
