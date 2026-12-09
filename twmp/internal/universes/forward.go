package universes

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mrdon/twvault/twmp/internal/users"
)

// Fast forwarding a day (docs/server.md, "Fast forward"). Once every
// member has played since the game's day began, any of them may move
// the game on a day, as if 24 hours had passed, whatever turns they have
// left: nobody misses a day they haven't had. A day begins with its
// night, the host's midnight, a hot seat day ending, or a fast forward
// alike, so after one everyone must play again before the next. The
// game's creator, its sysop, may turn it off (SetForward).

// SetForward turns fast forward on or off for the game. It can change
// any time.
func SetForward(ctx context.Context, db users.DB, id string, on bool) error {
	tag, err := db.Exec(ctx, `UPDATE universes SET allow_forward = $2 WHERE id = $1`, id, on)
	if err == nil && tag.RowsAffected() != 1 {
		err = ErrNotFound
	}
	return err
}

// Forward is whether a game may fast forward now, as of the game's date.
type Forward struct {
	Open bool // the creator allows it, and the game is ready and not over
	// Waiting are the members who haven't played on the game's date.
	Waiting []string
}

// Due reports whether the game may fast forward now.
func (f Forward) Due() bool { return f.Open && len(f.Waiting) == 0 }

// ForwardState reads whether the game may fast forward, with today the
// game's date. A member has played on it when their last saved call was
// on it (universe_members.out_day, written by each call's save).
func ForwardState(ctx context.Context, db users.DB, id string, today time.Time) (Forward, error) {
	var f Forward
	err := db.QueryRow(ctx, `SELECT u.allow_forward AND u.status = 'ready' AND NOT `+overSQL+`,
			coalesce(array_agg(coalesce(nullif(h.handle, ''), nullif(h.display_name, ''), 'a player') ORDER BY h.handle) FILTER (WHERE m.out_day IS DISTINCT FROM $2::date),
				'{}')
		FROM universes u
		LEFT JOIN universe_members m ON m.universe_id = u.id
		LEFT JOIN users h ON h.id = m.user_id
		WHERE u.id = $1 GROUP BY u.id`, id, dateOnly(today)).Scan(&f.Open, &f.Waiting)
	if err == pgx.ErrNoRows {
		err = ErrNotFound
	}
	return f, err
}

// GameToday is the game's date as the page can tell it without the
// game's files: a hot seat game's own day, once a turn has read it;
// otherwise the host's date plus the offset the last save recorded.
func (u *Universe) GameToday(now time.Time) time.Time {
	if day, _, ok := u.Today(now); ok {
		return day
	}
	return now.AddDate(0, 0, u.DayOffset)
}
