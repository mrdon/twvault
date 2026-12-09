package turns

import (
	"context"
	"time"

	"github.com/mrdon/twvault/internal/game"
	"github.com/mrdon/twvault/twmp/internal/universes"
)

// A game whose day ends when every player is done keeps its date in
// Postgres (universes.DayFor), not in the snapshot: the day can end
// between turns, when nobody has the game's files open. Each turn pins
// the restored game's calendar to that date before catching up, so the
// first turn of a new day runs its night and gives everyone fresh
// turns. Other games hand the calendar back to the host's clock.

// setCalendar pins or unpins the game in dir; it returns the pinned
// day, nil if the host's calendar turns the days.
func setCalendar(ctx context.Context, svc *Service, universeID, dir string) (*time.Time, error) {
	day, err := universes.DayFor(ctx, svc.Pool, universeID, game.GameNow(dir))
	if err != nil {
		return nil, err
	}
	if day == nil {
		return nil, game.UnpinCalendar(dir)
	}
	// Postgres's date comes back as midnight UTC: the same date here.
	local := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.Local)
	return day, game.PinCalendar(dir, local)
}

// doneDay is the game day the player finished in this turn, if they
// did: out of turns, or thrown out of the game destroyed (1.03d keeps a
// destroyed trader out until the next day). nil if they may play more.
func (t *Turn) doneDay() *time.Time {
	if t.day == nil {
		return nil
	}
	if e := t.Ending(); e.Destroyed || e.HasTurns && e.TurnsLeft <= 0 {
		return t.day
	}
	return nil
}

// dayRecord is what a save writes down about the game's calendar, for
// fast forwarding (forward.go) without unpacking the game.
type dayRecord struct {
	offset int // game.DayOffset
	// played is the game date the call was on: the member has played
	// since that day's night ran. Kept in universe_members.out_day
	// (migration 00027).
	played *time.Time
}

func (t *Turn) dayRecord() dayRecord {
	dir := t.gs.GameDir
	d := calendarDate(game.GameNow(dir))
	return dayRecord{offset: game.DayOffset(dir), played: &d}
}

// calendarDate is t's date as Postgres's date type takes it.
func calendarDate(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}
