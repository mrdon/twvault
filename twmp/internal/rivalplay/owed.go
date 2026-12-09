package rivalplay

import (
	"time"

	"github.com/mrdon/twvault/internal/tw103d/rolling"
	"github.com/mrdon/twvault/twmp/internal/play"
	"github.com/mrdon/twvault/twmp/internal/universes"
)

// A fast forward's progress (turns.RivalSlice.Report) weighs each rival
// by the turns it is owed, so they are read before anyone plays: the
// game's own record of the rival's turns, or a rolling game's grant
// worked out as grantRival will make it. Reading changes nothing.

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
	if g.mode.Rolling() {
		n, _, ok := grant(tr, g.mode.GrantHours, r.LastRunAt, g.now, limit)
		if !ok {
			return 0, nil
		}
		return n, nil
	}
	return min(tr.Turns, limit), nil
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
