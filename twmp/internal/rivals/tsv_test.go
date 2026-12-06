package rivals_test

import (
	"fmt"
	"strings"

	"github.com/mrdon/twvault/internal/tw103d/census"
	"github.com/mrdon/twvault/twmp/internal/rivals"
	"github.com/mrdon/twvault/twmp/internal/victory"
)

// tsvColumns is season.tsv's header: a row per rival per day, the same
// for TestSeason and TestSeasonVictory, so the lab's scripts read one
// format. Columns are only ever added at the end. twmp/docs/bots.md
// says what each means.
var tsvColumns = []string{"day", "rival", "turns", "trades", "credits_before", "credits_after", "holds",
	"experience", "rank", "sectors", "pair", "failures", "stopped", "wall_s", "error", "bank", "ship",
	"fighters", "shields", "stardock", "profit", "sold", "persona", "kills", "loot", "killed_by", "focus",
	"ambition", "trait", "ports", "hunt_turns", "attacks", "fighters_lost", "fighters_bought", "planets",
	"citadel", "treasury", "colonists", "alignment", "steals", "stolen", "busts", "planets_busted",
	"cloaked", "commissioned", "drive", "jumps", "estate_turns", "product_sales", "interest",
	"citadel_slept",
	// Added for round 3 (December 2026): the play order, and the
	// referee's census of the rival after its day.
	"seat", "order", "net", "census_credits", "census_bank", "treasuries", "census_experience",
	"area_pct", "planets_l0", "planets_l1", "planets_l2", "planets_l3", "planets_l4", "planets_l5",
	"planets_l6", "tolls_paid", "login_tax"}

// row writes seat's day. c is the census after it (nil: the census
// failed, and its columns are empty); order is its place in the day's
// play order, 1 first.
func (s *season) row(day, seat, order int, rep rivals.Report, err error, c *census.Census) {
	errText := ""
	if err != nil {
		errText = strings.ReplaceAll(err.Error(), "\t", " ")
	}
	v := []any{day, rep.Name, rep.TurnsUsed, rep.Trades, rep.CreditsBefore, rep.CreditsAfter, rep.Holds,
		rep.Experience, rep.Rank, rep.SectorsSeen, rep.Pair, rep.Failures, rep.Stopped,
		fmt.Sprintf("%.1f", rep.Wall.Seconds()), errText, rep.Bank, rep.ShipType, rep.Fighters, rep.Shields,
		rep.StarDock, rep.Profit, rep.Sold, s.persona(seat), rep.Kills, rep.Loot, rep.KilledBy, rep.Focus,
		rep.Ambition, rep.Persona.Trait, rep.Ports, rep.HuntTurns, rep.Attacks, rep.FightersLost,
		rep.FightersBought, rep.Planets, rep.Citadel, rep.Treasury, rep.Colonists, rep.Alignment,
		rep.Steals, rep.Stolen, rep.Busts, rep.PlanetsBusted, b2i(rep.Cloaked), b2i(rep.Commissioned),
		b2i(rep.Drive), rep.Jumps, rep.EstateTurns, rep.ProductSales, rep.InterestEarned, b2i(rep.Slept),
		seat + 1, order}
	v = append(v, s.standing(c, seasonNames[seat])...)
	v = append(v, rep.Tolls, rep.Taxed)
	cols := make([]string, len(v))
	for i, x := range v {
		cols[i] = fmt.Sprint(x)
	}
	fmt.Fprintln(s.tsv, strings.Join(cols, "\t"))
	s.tsv.Sync()
}

// standing is the census columns for name: net worth as the money win
// counts it, its parts, experience, the area it guards and its planets
// by citadel level. Empty without a census or the trader in it.
func (s *season) standing(c *census.Census, name string) []any {
	out := make([]any, 13)
	for i := range out {
		out[i] = ""
	}
	if c == nil {
		return out
	}
	p, ok := c.Player(name)
	if !ok {
		return out
	}
	st := victory.StandingOf(c, p)
	var levels [7]int
	for _, l := range st.Citadels {
		levels[min(max(l, 0), len(levels)-1)]++
	}
	area := 100 * float64(st.Guarded(s.guard)) / float64(st.Sectors)
	out = []any{st.Wealth(), st.Credits, st.Bank, st.Treasuries, st.Experience, fmt.Sprintf("%.1f", area)}
	for _, n := range levels {
		out = append(out, n)
	}
	return out
}
