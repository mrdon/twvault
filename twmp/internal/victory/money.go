package victory

import "fmt"

// Money is the most money: credits aboard, the Galactic Bank and the
// citadel treasuries of the planets a trader owns (Standing.Wealth).
const Money Win = "money"

// MaxMoney is the largest money target: past it, a typo.
const MaxMoney = 1_000_000_000

// merchantGold is a solo merchant rival's wealth by finish day
// (curveDays): medians of 30-day, 250-turn seasons over 5 seeds
// (rival improvement loop, December 2026). Round 1 raised 2M (fell on
// day 11) to 9M; once rivals vaulted their money it fell on day 25,
// so round 1b follows the new median (0.86/1.26/2.26/3.62/6.65/12.1M).
// Raised each round as rivals get faster.
var merchantGold = []float64{850_000, 1_250_000, 2_250_000, 3_600_000, 6_650_000, 12_000_000}

func init() { register(10, money{}) }

type money struct{}

func (money) ID() Win       { return Money }
func (money) Label() string { return "Most money" }
func (money) Unit() string  { return "Credits" }
func (money) Most() int64   { return MaxMoney }

// On: money starts off (December 2026). Nobody in the game sees
// anyone's money, so a race for it can't be answered, and a solo
// merchant won it on day 30 without ever meeting a rival; experience
// is public in the rankings and a kill takes some of it. Stored games
// keep money if they have it, and a creator may still switch it on.
func (money) On() bool        { return false }
func (money) Params() []Param { return nil }

// Default follows merchant rivals, scaled by the turns a player has.
func (money) Default(p Pace) Target {
	return Target{Win: Money, Amount: roundTo(interp(p.Finish, merchantGold)*p.Scale, 50_000)}
}

func (money) Check(Target) error { return nil }

func (money) Measure(t Target, s Standing) Progress { return reached(t, s.Wealth(), t.Amount) }

func (money) Reached(t Target, p Progress) string {
	return Credits(p.Value) + " of " + Credits(t.Amount) + " credits"
}

func (money) Describe(t Target) string { return Credits(t.Amount) + " credits" }

func (money) Warn(t Target, who string) string {
	return "Galactic Bank auditors report " + who + "'s fortune nearing " + Credits(t.Amount) + " credits."
}

func (money) Complete(t Target, who string) string {
	return fmt.Sprintf("Galactic Bank auditors report %s's fortune past %s credits. If it lasts %s, %s wins.",
		who, Credits(t.Amount), days(t.Hold), who)
}
