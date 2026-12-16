package game

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// A game may also be set in another year than the host's (a server
// whose games are set in 1992, say). Its era is a whole number of days
// between the host's calendar and the one the game's days count from:
// days, not years, so each host day is one game day, with no Feb 29
// skipped or repeated. The day offset and pins (gameclock.go) count from
// the shifted calendar, so a game set in the past still only moves
// forward. The machine's clock starts on it (Session.now), so recordings
// keep it and replays need nothing more.

// eraFile holds the game's era in days ("-8766"); none means 0.
const eraFile = ".tw-era"

// Era is how many days the calendar the game's days count from is from
// the host's (negative: in the past).
func Era(gameDir string) int {
	b, _ := os.ReadFile(filepath.Join(gameDir, eraFile))
	n, _ := strconv.Atoi(strings.TrimSpace(string(b)))
	return n
}

// SetYear sets a new game in year: its era becomes the days from the
// host's today to the same date in year. Call it before the game first
// runs (its setup): a game already played, moved into the past, would
// find its own dates in the future: traders last on long after today,
// and a night's maintenance already run years ahead.
func SetYear(gameDir string, year int) error {
	now := time.Now()
	days := daysBetween(now, time.Date(year, now.Month(), now.Day(), 0, 0, 0, 0, time.Local))
	return os.WriteFile(filepath.Join(gameDir, eraFile), []byte(fmt.Sprintf("%d\n", days)), 0o644)
}

// SetEraBack moves the game's calendar back days (on, if negative) by
// shifting its era, as if that many fewer host days had passed: a host
// restoring a game saved days ago puts it back on the date it was saved
// on, so its own dates (traders last on, the last night run) are where
// they were and no missed nights run. Nothing in the game's files moves.
func SetEraBack(gameDir string, days int) error {
	if days == 0 {
		return nil
	}
	return os.WriteFile(filepath.Join(gameDir, eraFile), []byte(fmt.Sprintf("%d\n", Era(gameDir)-days)), 0o644)
}

// DaysSince is how many host days (midnights) have passed from t to now.
func DaysSince(t time.Time) int {
	now := time.Now()
	return daysBetween(t.In(now.Location()), now)
}

// HostOffset is how many days the game's date is from the host's: its
// era and its day offset together, negative for a game in the past.
// A host that knows it can tell the game's date without the game's
// files (the host's plus this).
func HostOffset(gameDir string) int {
	return Era(gameDir) + DayOffset(gameDir)
}

// hostNow is the host's time on the calendar the game's days count from.
func hostNow(gameDir string) time.Time {
	return time.Now().AddDate(0, 0, Era(gameDir))
}
