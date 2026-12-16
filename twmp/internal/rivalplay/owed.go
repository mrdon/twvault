package rivalplay

import (
	"fmt"
	"time"

	"github.com/mrdon/twvault/internal/tw103d/rolling"
	"github.com/mrdon/twvault/twmp/internal/play"
	"github.com/mrdon/twvault/twmp/internal/universes"
)

// A fast forward's progress (turns.RivalSlice.Report) weighs each rival
// by the turns it is owed, so they are read before anyone plays: the
// game's own record of the rival's turns (with the refill its first
// login of the day will bring), or a rolling game's grant worked out as
// grantRival will make it. Reading changes nothing.

// owedTurns is the turns rival r is owed for a fast forward's day in
// the game in dir: 0 for one sitting out or with nothing to play.
func owedTurns(dir string, r universes.Rival, g gameInfo, limit int, ahead time.Duration) (int, error) {
	if benched(r, g.now) {
		return 0, nil
	}
	if g.mode.Rolling() && ahead > 0 {
		last := g.now.Add(-ahead)
		r.LastRunAt = &last
	}
	var tr rolling.Trader
	found, err := rolling.Update(dir, r.Name, func(t rolling.Trader) int {
		tr = t
		return t.Turns // unchanged: Update writes nothing
	})
	if err != nil {
		return 0, err
	}
	if !found {
		// A new trader: the game gives it a day.
		n, err := rolling.PerDay(dir)
		if err != nil {
			return 0, err
		}
		return min(n, limit), nil
	}
	if tr.WaitDays > 0 {
		return 0, nil // destroyed: the game keeps it out today
	}
	if g.mode.Rolling() {
		n, _, ok := grant(tr, g.mode, r.LastRunAt, g.now)
		if !ok {
			return 0, nil
		}
		return min(n, limit), nil
	}
	return min(classicOwed(tr), limit), nil
}

// classicOwed is the turns a trader of a game with the daily refill
// will have once logged in. Before its first login of a game day the
// record holds yesterday's leftover, which the game then fills up to
// the ship's day: a rival read as owed 16 went on to play 976.
func classicOwed(tr rolling.Trader) int {
	if tr.NewDay && !tr.Destroyed {
		return max(tr.Turns, int(tr.DayShare*float64(tr.PerDay)))
	}
	return tr.Turns
}

// waitDays is how many more days the game keeps rival name's trader
// out after its ship was destroyed: 0 when it may play (or has no
// trader yet). Reading changes nothing.
func waitDays(dir, name string) (int, error) {
	var days int
	_, err := rolling.Update(dir, name, func(t rolling.Trader) int {
		days = t.WaitDays
		return t.Turns
	})
	return days, err
}

// lockedOut is the report of a rival the game keeps out for days.
func lockedOut(days int) string {
	if days == 1 {
		return "destroyed, back in 1 day"
	}
	return fmt.Sprintf("destroyed, back in %d days", days)
}

// plan reports who plays, in order, with the turns each is owed.
func plan(dir string, slots []int, g gameInfo, limit int, ahead time.Duration) ([]play.RivalOwed, error) {
	out := make([]play.RivalOwed, 0, len(slots))
	for _, slot := range slots {
		r := g.rivals[slot]
		n, err := owedTurns(dir, r, g, limit, ahead)
		if err != nil {
			return nil, err
		}
		out = append(out, play.RivalOwed{Name: r.Name, Owed: n})
	}
	return out, nil
}
