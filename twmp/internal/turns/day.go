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
// did (callState.doneDay).
func (t *Turn) doneDay() *time.Time {
	return callState{Day: t.day, Ending: t.Ending()}.doneDay()
}

// dayRecord is what a save writes down about the game's calendar, for
// fast forwarding (forward.go) without unpacking the game.
type dayRecord struct {
	offset int // game.HostOffset: negative for a game set in the past
	// played is the game date the call was on: the member has played
	// since that day's night ran. Kept in universe_members.out_day
	// (migration 00027).
	played *time.Time
}

// dayRecordOf is the record for the game in dir.
func dayRecordOf(dir string) dayRecord {
	d := calendarDate(game.GameNow(dir))
	return dayRecord{offset: game.HostOffset(dir), played: &d}
}

// ends is when the call's game day ends on the host's clock, for a game
// whose day turns at midnight: the host's midnight after the day, less
// the days the game's calendar runs ahead (universes.last_day_ends).
func (d dayRecord) ends() *time.Time {
	if d.played == nil {
		return nil
	}
	p := *d.played
	at := time.Date(p.Year(), p.Month(), p.Day()+1-d.offset, 0, 0, 0, 0, time.Local)
	return &at
}

// calendarDate is t's date as Postgres's date type takes it.
func calendarDate(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}
