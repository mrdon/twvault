package universes

import (
	"context"
	"time"

	"github.com/mrdon/twvault/twmp/internal/users"
)

// Fast forwarding a day (docs/server.md, "Fast forward"). A player who
// has spent their turns waits for the game's next day: midnight in a
// classic game, the refresh in a rolling one. When every player has,
// nobody loses anything if the game moves on a day now, as if 24 hours
// had passed: its calendar moves on a day, so it runs that much ahead
// of the host's from then on. A game whose day ends when everyone's
// done has already turned it by then, so it isn't offered there.

// ForwardDue reports whether the game may fast forward a day now, with
// today the game's date. The game is ready and not over, and every
// member's last call since the last fast forward ended out of turns (or
// destroyed): in a classic, midnight game on today, since midnight
// refills them; in a rolling game on any day, since turns come by the
// hour and clearing out_day after each fast forward stops a run of them
// with nobody playing.
func ForwardDue(ctx context.Context, db users.DB, id string, today time.Time) (bool, error) {
	var ok bool
	err := db.QueryRow(ctx, `SELECT u.status = 'ready' AND NOT `+overSQL+` AND (
			u.turn_mode = 'classic' AND u.day_ends = 'midnight' AND NOT EXISTS (SELECT 1 FROM universe_members m
				WHERE m.universe_id = u.id AND m.out_day IS DISTINCT FROM $2::date)
			OR u.turn_mode = 'rolling' AND NOT EXISTS (SELECT 1 FROM universe_members m
				WHERE m.universe_id = u.id AND m.out_day IS NULL))
		FROM universes u WHERE u.id = $1`, id, dateOnly(today)).Scan(&ok)
	return ok, err
}

// HostToday is the game's date as the page can tell it without the
// game's files: the host's date plus the offset the last save recorded.
// Only a midnight game's; a DayAllDone game keeps its own (Today).
func (u *Universe) HostToday(now time.Time) time.Time {
	return now.AddDate(0, 0, u.DayOffset)
}
