package victory

import "fmt"

// Money is the most money: credits aboard, the Galactic Bank and the
// citadel treasuries of the planets a trader owns (Standing.Wealth).
const Money Win = "money"

// MaxMoney is the largest money target: past it, a typo.
const MaxMoney = 1_000_000_000

// merchantGold is merchant rivals' wealth by finish day (curveDays):
// days 5-21 are the medians over ~600 rival-days of 250-turn seasons,
// December 2026; day 30 is extrapolated. A PLACEHOLDER (see Defaults).
var merchantGold = []float64{873_000, 1_128_000, 1_406_000, 1_593_000, 1_813_000, 2_000_000}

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
