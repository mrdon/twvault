package game

import (
	"errors"
	"time"
)

// A BBS ran its nightly event every night whether anyone called or not.
// A game kept on a server that only wakes it when someone plays (or a
// game copied back after a while) has missed those nights. CatchUp runs
// them afterwards, one per missed day in order, each on its own date, so
// the game comes back as if the event had run all along: ports regrow
// and idle traders age day by day, not all at once.

// MissedDays is how many days of daily maintenance the game is owed:
// the days on its calendar since the maintenance last ran, today
// included. It is 0 when it ran today (or the version has none), and 1
// when it has never run.
func MissedDays(v Version, gameDir string) int {
	if len(v.Daily) == 0 {
		return 0
	}
	last, ok := lastMaintained(gameDir)
	if !ok {
		return 1
	}
	return max(daysBetween(last, GameNow(gameDir)), 0)
}

// daysBetween counts calendar days from a to b, ignoring the time of day
// and daylight-saving changes.
func daysBetween(a, b time.Time) int {
	da := time.Date(a.Year(), a.Month(), a.Day(), 0, 0, 0, 0, time.UTC)
	db := time.Date(b.Year(), b.Month(), b.Day(), 0, 0, 0, 0, time.UTC)
	return int(db.Sub(da).Hours() / 24)
}

// CatchUp runs the daily maintenance (the game's own, then the sysop's
// add-ons) once for each day in MissedDays, oldest first, with the
// game's clock on that day. limit caps how many days run (the latest
// ones; 0 means no cap), so a game left for years doesn't take an hour
// to wake. It returns how many days it ran. Call it holding the game's
// lock (Lock), with the player out of the game; status receives progress
// messages.
func (s *Session) CatchUp(limit int, status func(string)) (int, error) {
	if s.othersOn() {
		return 0, errors.New("other players are on this game; the days can't change under them")
	}
	if s.Version.HasSetup() && !s.SetUp() {
		return 0, errors.New("this game is not set up yet")
	}
	n := MissedDays(s.Version, s.GameDir)
	if limit > 0 {
		n = min(n, limit)
	}
	now := GameNow(s.GameDir)
	defer func() { s.asOf = time.Time{} }()
	ran := 0
	for back := n - 1; back >= 0; back-- {
		s.asOf = now.AddDate(0, 0, -back)
		status("Maintenance for " + s.asOf.Format("Monday, January 2, 2006") + "...")
		ok, err := s.maintain(func(string) {})
		if err != nil {
			return ran, err
		}
		if !ok {
			break // the version's DailyWhen says not now; neither later days
		}
		ran++
	}
	return ran, nil
}
