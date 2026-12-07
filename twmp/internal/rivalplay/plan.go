package rivalplay

import (
	"context"
	"errors"
	"math"
	"time"

	"github.com/mrdon/twvault/internal/tw103d/rolling"
	"github.com/mrdon/twvault/twmp/internal/rivals"
	"github.com/mrdon/twvault/twmp/internal/universes"
)

// The slice's plan: who goes in what order, who fits in the time, and
// what a rolling game grants. Pure, so the tests can check it without
// running the game.

// minWall is the least time a rival is started with: about a 100-turn
// day at half a core. One with less left in the slice waits for the
// next.
const minWall = 2 * time.Second

// order is the slots of n rivals in the order they play this slice:
// rivals.Order's rotation, turned by the game's cursor instead of the
// date, since a game can have several slices a day (or none).
func order(n, cursor int) []int {
	return rivals.Order(n, time.Unix(int64(cursor)*86400, 0).UTC())
}

// nextCursor turns the order on after a slice in which played of n
// rivals played: the first skipped goes first next time, and when all
// played the next in line does, so nobody always gets the ports first.
func nextCursor(cursor, n, played int) int {
	if n <= 0 {
		return cursor
	}
	if played <= 0 || played >= n {
		played = 1
	}
	return (cursor + played) % n
}

// errOutOfTime is a rival stopped by the slice's time: its game hung up
// as on a dropped carrier and saved, so what it did stands.
var errOutOfTime = errors.New("out of time")

// runSlice plays the rivals in turn while the budget lasts. play gets
// each rival with the time left (one with nothing to play just
// returns). A rival that doesn't fit is skipped, and so is everyone
// after it (they go first next time). It returns how many had their
// go, and stops at the first error, except running out of time, which
// ends the slice but keeps it.
func runSlice(ctx context.Context, slots []int, budget time.Duration, since func() time.Duration,
	play func(ctx context.Context, slot int, wall time.Duration) error) (gone int, err error) {
	for _, slot := range slots {
		left := budget - since()
		if left < minWall {
			break
		}
		err := play(ctx, slot, left)
		if errors.Is(err, errOutOfTime) {
			return gone + 1, nil
		}
		if err != nil {
			return gone, err
		}
		gone++
	}
	return gone, nil
}

// grant is a rolling game's turns for a rival's slice: the rival's
// ship's share of a day for each whole interval since its last run (one
// interval on its first), at most limit, replacing what it holds. There
// is no bank: the whole intervals are used up however few turns they
// gave, so time a rival waited is not paid out later. at is the new
// last run, play whether there is anything to play: a destroyed trader
// is left as it is but plays, to come back as the game allows.
func grant(tr rolling.Trader, hours int, last *time.Time, now time.Time, limit int) (turns int, at time.Time, play bool) {
	if tr.Destroyed {
		return tr.Turns, now, true
	}
	interval := time.Duration(hours) * time.Hour
	blocks, at := 1, now
	if last != nil {
		blocks = int(now.Sub(*last) / interval)
		at = last.Add(time.Duration(blocks) * interval)
	}
	if blocks <= 0 {
		return tr.Turns, *last, false
	}
	perHour := tr.DayShare * float64(tr.PerDay) / 24
	n := int(math.Floor(perHour * float64(blocks*hours)))
	n = max(0, min(n, limit, rolling.MaxTurns))
	return n, at, n > 0
}

// benchFor is how long a rival whose slice failed sits out. A failure
// drops the whole slice (the game's files can't be trusted after it),
// so a rival that fails every time would otherwise lose every other
// rival's work too: now it costs them one slice in benchFor.
const benchFor = 6 * time.Hour

// benched says whether r sits out this slice.
func benched(r universes.Rival, now time.Time) bool {
	return r.LastErrorAt != nil && now.Sub(*r.LastErrorAt) < benchFor
}

// failedLast moves rivals whose last slice failed to the end of the
// order, keeping the rest as they were: when one is tried again and
// fails, the others have already played.
func failedLast(slots []int, rs []universes.Rival) []int {
	out := make([]int, 0, len(slots))
	var last []int
	for _, s := range slots {
		if rs[s].LastErrorAt != nil {
			last = append(last, s)
		} else {
			out = append(out, s)
		}
	}
	return append(out, last...)
}
