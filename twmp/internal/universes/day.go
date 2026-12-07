package universes

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mrdon/twvault/twmp/internal/users"
)

// When a game's day ends (docs/server.md, "When the day ends"). A
// TradeWars day refills every trader's turns, and it is the game's date
// that does it, not the nightly maintenance. By default the day turns
// at the host's midnight, as on a BBS. A game whose creator chose
// DayAllDone ends its day once every player is done, or DayHours after
// it began if someone isn't: twmp then keeps the game's date itself
// (GameDay), and each turn pins the game's calendar to it, so a small
// group that plays quickly needn't wait for midnight.
const (
	DayAtMidnight = "midnight"
	DayAllDone    = "all_done"

	DefaultDayHours = 24
	MaxDayHours     = 168
)

// ErrBadDay: not a choice the form offers.
var ErrBadDay = errors.New("choose when the day ends, and a deadline of 1 to 168 hours")

// SetDayEnds changes when the game's day ends; it can change any time.
// Switching to DayAllDone starts the first such day now, on the game's
// date as the next turn finds it; switching back hands the date to the
// host's calendar again, without turning it back (game.UnpinCalendar).
func SetDayEnds(ctx context.Context, db users.DB, id, ends string, hours int) error {
	if ends != DayAtMidnight && ends != DayAllDone || hours < 1 || hours > MaxDayHours {
		return ErrBadDay
	}
	// The right-hand sides read the row as it was. A rolling game keeps
	// midnight (ErrRollingDay); the table refuses anything else too.
	var rolling bool
	err := db.QueryRow(ctx, `WITH r AS (SELECT turn_mode = 'rolling' AS rolling FROM universes WHERE id = $1),
		up AS (UPDATE universes SET day_ends = $2, day_hours = $3,
			game_day = CASE WHEN $2 = 'all_done' AND day_ends = 'all_done' THEN game_day END,
			day_started_at = CASE WHEN $2 = 'all_done' THEN
				CASE WHEN day_ends = 'all_done' THEN day_started_at ELSE now() END END
		WHERE id = $1 AND NOT (turn_mode = 'rolling' AND $2 = 'all_done'))
		SELECT rolling FROM r`, id, ends, hours).Scan(&rolling)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return ErrNotFound
	case err == nil && rolling && ends == DayAllDone:
		return ErrRollingDay
	}
	return err
}

// Today is the game's day as of now for a DayAllDone game, counting
// deadlines that have passed since anyone wrote it down, and when that
// day's deadline is. ok is false for other games, and before the first
// turn has read the game's date.
func (u *Universe) Today(now time.Time) (day, deadline time.Time, ok bool) {
	if u.DayEnds != DayAllDone || u.GameDay == nil || u.DayStartedAt == nil {
		return time.Time{}, time.Time{}, false
	}
	return rollDay(*u.GameDay, *u.DayStartedAt, u.DayHours, now)
}

// DoneToday reports whether the asking member is done for the game's
// day as of now.
func (u *Universe) DoneToday(now time.Time) bool {
	day, _, ok := u.Today(now)
	return ok && u.DoneDay != nil && sameDay(*u.DoneDay, day)
}

func rollDay(gameDay, started time.Time, hours int, now time.Time) (day, deadline time.Time, ok bool) {
	length := time.Duration(max(hours, 1)) * time.Hour
	passed := 0
	if now.After(started) {
		passed = int(now.Sub(started) / length)
	}
	return gameDay.AddDate(0, 0, passed), started.Add(time.Duration(passed+1) * length), true
}

// DayFor is the date a turn starting now pins the game's calendar to:
// the game's day after any deadlines that have passed, which it writes
// down. nil means the host's calendar turns the days (DayAtMidnight).
// gameNow is the game's own date as restored, used the first time.
func DayFor(ctx context.Context, db users.DB, id string, gameNow time.Time) (*time.Time, error) {
	ends, day, err := RollDay(ctx, db, id)
	if err != nil || ends != DayAllDone {
		return nil, err
	}
	if day != nil {
		return day, nil
	}
	err = db.QueryRow(ctx, `UPDATE universes SET game_day = coalesce(game_day, $2::date),
			day_started_at = coalesce(day_started_at, now())
		WHERE id = $1 RETURNING game_day`, id, dateOnly(gameNow)).Scan(&day)
	return day, err
}

// RollDay writes down the days whose deadlines have passed, and returns
// when the game's day ends and its date (nil if not written down yet).
func RollDay(ctx context.Context, db users.DB, id string) (ends string, day *time.Time, err error) {
	err = db.QueryRow(ctx, `UPDATE universes SET
			game_day = game_day + d.passed,
			day_started_at = day_started_at + d.passed * make_interval(hours => day_hours)
		FROM (SELECT id, CASE WHEN day_ends = 'all_done' AND game_day IS NOT NULL AND now() > day_started_at
				THEN floor(extract(epoch FROM now() - day_started_at) / (day_hours * 3600))::int
				ELSE 0 END AS passed
			FROM universes WHERE id = $1) d
		WHERE universes.id = d.id
		RETURNING day_ends, game_day`, id).Scan(&ends, &day)
	if errors.Is(err, pgx.ErrNoRows) {
		err = ErrNotFound
	}
	return ends, day, err
}

// MarkDone records that the member is done for the game's day day (out
// of turns, destroyed, or they said so), and ends the day if every
// member now is. A day that has already ended is left alone. Call it in
// a transaction: it locks the universe's row first, so two members
// finishing at once can't both miss that they were the last.
func MarkDone(ctx context.Context, tx pgx.Tx, universeID, userID string, day time.Time) (ended bool, err error) {
	var gameDay *time.Time
	var ends string
	err = tx.QueryRow(ctx, `SELECT day_ends, game_day FROM universes WHERE id = $1 FOR UPDATE`, universeID).
		Scan(&ends, &gameDay)
	if err != nil || ends != DayAllDone || gameDay == nil || !sameDay(*gameDay, day) {
		return false, err
	}
	if _, err := tx.Exec(ctx, `UPDATE universe_members SET done_day = $3
		WHERE universe_id = $1 AND user_id = $2`, universeID, userID, dateOnly(day)); err != nil {
		return false, err
	}
	tag, err := tx.Exec(ctx, `UPDATE universes u SET game_day = u.game_day + 1, day_started_at = now()
		WHERE u.id = $1 AND NOT EXISTS (SELECT 1 FROM universe_members m
			WHERE m.universe_id = u.id AND m.done_day IS DISTINCT FROM u.game_day)`, universeID)
	return err == nil && tag.RowsAffected() == 1, err
}

// dateOnly is t's calendar date, as Postgres's date type holds it.
func dateOnly(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

func sameDay(a, b time.Time) bool {
	return a.Year() == b.Year() && a.Month() == b.Month() && a.Day() == b.Day()
}
