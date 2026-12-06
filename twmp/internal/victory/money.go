package victory

import "fmt"

// Money is the most money: credits aboard, the Galactic Bank and the
// citadel treasuries of the planets a trader owns (Standing.Wealth).
const Money Win = "money"

// MaxMoney is the largest money target: past it, a typo.
const MaxMoney = 1_000_000_000

// merchantGold is a solo merchant rival's wealth by finish day
// (curveDays): medians of 30-day, 250-turn seasons over 5 seeds
// (calibration round 1, December 2026). The old 2M target fell on day
// 11. Raised each round as rivals get faster.
var merchantGold = []float64{1_100_000, 1_450_000, 1_900_000, 2_300_000, 4_700_000, 9_000_000}

func init() { register(10, money{}) }

type money struct{}

func (money) ID() Win         { return Money }
func (money) Label() string   { return "Most money" }
func (money) Unit() string    { return "Credits" }
func (money) Most() int64     { return MaxMoney }
func (money) Params() []Param { return nil }

// Default follows merchant rivals, scaled by the turns a player has.
func (money) Default(p Pace) Target {
	return Target{Win: Money, Amount: roundTo(interp(p.Finish, merchantGold)*p.Scale, 50_000)}
}

func (money) Check(Target) error { return nil }

func (money) Measure(t Target, s Standing) Progress { return reached(t, s.Wealth(), t.Amount) }

func (money) Describe(t Target) string { return Credits(t.Amount) + " credits" }

func (money) Warn(t Target, who string) string {
	return "Galactic Bank auditors report " + who + "'s fortune nearing " + Credits(t.Amount) + " credits."
}

func (money) Complete(t Target, who string) string {
	return fmt.Sprintf("Galactic Bank auditors report %s's fortune past %s credits. If it lasts %s, %s wins.",
		who, Credits(t.Amount), days(t.Hold), who)
}
