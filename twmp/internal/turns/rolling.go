package turns

import (
	"math"
	"time"

	"github.com/mrdon/twvault/internal/tw103d/rolling"
	"github.com/mrdon/twvault/twmp/internal/universes"
)

// Rolling turns (docs/server.md). The game's own refill is patched out
// (fixes.RollingTurns), so twmp adds the turns: as each call opens,
// after the missed nights and before the game starts, the trader gets
// their ship's share of a day for every whole refresh interval since
// their last grant, up to a bank of a few days. The grant goes into the
// trader's own record and the grant time into Postgres when the call is
// saved, together, so a call that isn't saved grants nothing.

// rollingGrant is one trader's grant, worked out from what the game and
// Postgres hold.
type rollingGrant struct {
	mode universes.TurnMode
	now  time.Time
	// at is when the member's turns were last counted up to; nil
	// before the first call that found their trader.
	at *time.Time
}

// grant returns the trader's turns after the grant and the new grant
// time.
//
//   - The first grant only starts the clock: a new trader already got
//     a day's turns from the game.
//   - A destroyed trader gets nothing, and their clock restarts: the
//     game gives them a fresh day when they come back.
//   - A full bank (or one over the cap, after a trade-in to a smaller
//     ship) gets nothing and restarts the clock, so time spent full
//     doesn't pile up to be paid out the moment they spend.
//   - Otherwise turns come for whole intervals only, and the clock
//     moves on by just the time the whole turns granted are worth, so
//     neither the rest of an interval nor a fraction of a turn is lost.
func (g rollingGrant) grant(tr rolling.Trader) (turns int, at time.Time) {
	day := tr.DayShare * float64(tr.PerDay)
	limit := min(rolling.MaxTurns, int(math.Floor(float64(g.mode.BankDays)*day)))
	perHour := day / 24
	if g.at == nil || tr.Destroyed || tr.Turns >= limit || perHour <= 0 {
		return tr.Turns, g.now
	}
	interval := time.Duration(g.mode.GrantHours) * time.Hour
	blocks := g.now.Sub(*g.at) / interval
	if blocks <= 0 {
		return tr.Turns, *g.at
	}
	add := int(math.Floor(perHour * (blocks * interval).Hours()))
	if tr.Turns+add >= limit {
		return limit, g.now
	}
	worth := time.Duration(float64(add) / perHour * float64(time.Hour)).Truncate(time.Microsecond)
	return tr.Turns + add, g.at.Add(worth)
}

// RollingGrant is a trader's turns after a grant by the players' rule
// (grant), and the new grant time: last is the time it was last counted
// up to, nil before the first. Computer rivals bank by it too
// (rivalplay), so a player who stays away a few days comes back to
// rivals who got no more of those days than they did.
func RollingGrant(mode universes.TurnMode, last *time.Time, now time.Time, tr rolling.Trader) (int, time.Time) {
	return rollingGrant{mode: mode, now: now, at: last}.grant(tr)
}

// apply grants the turns of the trader the caller name plays in the
// game in dir. It returns the new grant time, or nil to leave it as it
// was: the trader doesn't exist yet (or was deleted), so the game will
// give them a day of its own.
func (g rollingGrant) apply(dir, name string) (*time.Time, error) {
	var at time.Time
	found, err := rolling.Update(dir, name, func(tr rolling.Trader) (turns int) {
		turns, at = g.grant(tr)
		return turns
	})
	if !found || err != nil {
		return nil, err
	}
	return &at, nil
}
