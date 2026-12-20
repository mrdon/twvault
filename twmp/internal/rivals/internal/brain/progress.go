package brain

import (
	"fmt"
	"slices"
	"time"

	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/goals"
	"github.com/mrdon/twvault/twmp/internal/rivals/world"
)

// targets is the game's wins as its page shows every player
// (world.Wins), with what the ambition layer reads from them: a rival
// weighs its ambitions by how far it has come toward each
// (paceFactor). Wins the rival doesn't know leave its flavors alone to
// choose, as before.
type targets world.Wins

// known says whether the rival knows the game's wins.
func (t targets) known() bool {
	return !t.Began.IsZero() && (t.anyTarget() || t.Score)
}

// on says whether the rules have a win for ambition a: its target, or
// in a scored game without targets the part of the score it builds
// (net worth, experience, colonists and citadels, sectors held). A
// game with targets races for them as before. Capitals isn't
// built (victories.md), so it is never on: in a 7-day scored game
// without targets a raider reached for it and did nothing about it.
func (t targets) on(a agent.Ambition) bool {
	if t.target(a) {
		return true
	}
	switch a {
	case agent.MostMoney, agent.MostExperience, agent.PlanetBases, agent.AreaOfControl:
		return t.Score && !t.anyTarget()
	}
	return false
}

// anyTarget says whether the rules set a target for any win.
func (t targets) anyTarget() bool {
	return t.Money > 0 || t.Experience > 0 || t.Bases > 0 || t.Area > 0
}

// target says whether the rules set a target for ambition a's win.
func (t targets) target(a agent.Ambition) bool {
	switch a {
	case agent.MostMoney:
		return t.Money > 0
	case agent.MostExperience:
		return t.Experience > 0
	case agent.PlanetBases:
		return t.Bases > 0 && t.BaseLevel > 0
	case agent.AreaOfControl:
		return t.Area > 0
	}
	return false
}

// share is the rival's own progress toward ambition a's target, as a
// share of it (1: reached), from what it knows of itself only (fog of
// war): its wealth and treasuries, experience, planets and realm.
func (t targets) share(w *world.World, a agent.Ambition) float64 {
	switch a {
	case agent.MostMoney:
		return float64(w.Wealth()+w.Treasuries()) / float64(t.Money)
	case agent.MostExperience:
		// Experience can be bought with planet busts (goals/veteran.go),
		// so what the rival's riches would buy counts as well.
		return float64(goals.ExpWithin(w)) / float64(t.Experience)
	case agent.PlanetBases:
		return t.baseShare(w)
	case agent.AreaOfControl:
		sectors := t.Sectors
		if sectors == 0 {
			sectors = max(w.MaxSector(), 1)
		}
		held := 0
		for _, s := range w.Claims() {
			if w.Claimed(s) >= max(t.AreaFighters, 1) {
				held++
			}
		}
		return float64(held) * 100 / float64(t.Area*sectors)
	}
	return 0
}

// baseShare credits each planet for the way it has come to BaseLevel: a
// level under construction counts half, a planet without a citadel a
// fifth of one, so the share grows with the work and not only on the
// days a level finishes. The best Bases planets count.
func (t targets) baseShare(w *world.World) float64 {
	var credit []float64
	for _, pl := range w.Estate.Planets {
		n := w.Now(pl)
		v := float64(n.Citadel)
		switch {
		case n.BuildDays > 0:
			v += 0.5
		case n.Citadel == 0:
			v = 0.2
		}
		credit = append(credit, min(1, v/float64(t.BaseLevel)))
	}
	slices.Sort(credit)
	slices.Reverse(credit)
	sum := 0.0
	for _, c := range credit[:min(len(credit), t.Bases)] {
		sum += c
	}
	return sum / float64(t.Bases)
}

// paceDays are the days of a 30-day season the pace shares are
// measured at, and pace each win's share of its finish then for an
// unhindered rival of the matching persona (rival seasons, December
// 2026: solo merchant money, solo warlord area, solo baron bases as
// baseShare counts them). Experience is mostly bought with riches
// (ExpWithin), so it keeps money's pace. On pace is the same share of
// the target at the same share of the game, whatever the win.
var (
	paceDays  = []float64{5, 7, 10, 14, 21, 30}
	moneyPace = []float64{0.07, 0.10, 0.19, 0.30, 0.55, 1}
	pace      = map[agent.Ambition][]float64{
		agent.MostMoney:      moneyPace,
		agent.MostExperience: moneyPace,
		agent.AreaOfControl:  {0.08, 0.14, 0.26, 0.40, 0.71, 1},
		agent.PlanetBases:    {0.05, 0.10, 0.25, 0.45, 0.75, 1},
	}
)

// expected is ambition a's on-pace share on day (from 1) of the game.
func (t targets) expected(a agent.Ambition, day int) float64 {
	days := t.Days
	if days <= 0 {
		days = 30
	}
	d := float64(day) * 30 / float64(days)
	ys := pace[a]
	if d <= paceDays[0] {
		return ys[0] * d / paceDays[0]
	}
	for i := 1; i < len(paceDays); i++ {
		if d <= paceDays[i] {
			f := (d - paceDays[i-1]) / (paceDays[i] - paceDays[i-1])
			return ys[i-1] + f*(ys[i]-ys[i-1])
		}
	}
	return 1
}

// The pace factor's bounds, in percent, and the days over which the
// rival comes to trust it: early on every share is a few days' noise.
const (
	paceLow, paceHigh = 25, 200
	paceTrust         = 10
)

// paceFactor is the percent by which progress moves ambition a's score:
// its share of the target over the on-pace share for the day, so a win
// the rival is ahead of the pace for counts up to twice, one it is far
// behind on a quarter, trusted more each day up to paceTrust. Each win's
// target is set so an unhindered rival of its persona reaches it at the
// finish, so the factors compare across wins: this is how far the
// rival is from each win against the pace that takes it.
func (t targets) paceFactor(w *world.World, a agent.Ambition) (int, string) {
	day := w.Age(t.Began.Format(time.DateOnly)) + 1
	if day < 1 || day > 1<<10 {
		return 100, ""
	}
	if !t.target(a) {
		return 100, "scored, no target" // nothing to measure a pace against
	}
	share, want := t.share(w, a), t.expected(a, day)
	ratio := paceHigh
	if want > 0 {
		ratio = min(paceHigh, max(paceLow, int(share*100/want)))
	}
	trust := min(day-1, paceTrust)
	f := 100 + (ratio-100)*trust/paceTrust
	return f, fmt.Sprintf("%.0f%% of target, pace %.0f%%: ×%d%%", share*100, want*100, f)
}

// weigh moves each ambition's flavor score by the rival's progress
// toward its win, and turns off ambitions whose win the game doesn't
// have. "Just a trader" isn't racing anyone, so it is left as it is.
func (t targets) weigh(w *world.World, opts []agent.Option) {
	for i, o := range opts {
		a := agent.Ambition(o.Name)
		switch {
		case a == agent.NoAmbition:
		case !t.on(a):
			opts[i].Score = 0
			opts[i].Why += "; not a win in this game"
		default:
			f, why := t.paceFactor(w, a)
			opts[i].Score = o.Score * f / 100
			opts[i].Why += "; " + why
		}
	}
}
