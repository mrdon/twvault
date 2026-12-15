package game

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// A game keeps its own calendar: the host's, moved on by a whole number
// of days each time the player asks for the next day (NextDay). Every
// program run on the game (the game itself, its maintenance, the sysop's
// add-ons) reads the date from that calendar, so they agree on what day
// it is, as programs on one BBS machine did. twvault is a single-player
// playground; time travel only ever goes forward.

// clockFile holds the game's calendar, in the game directory: the day
// offset ("3"), or a pinned date ("pin 2026-12-05", PinCalendar). The
// era (gameera.go) is kept apart: it is fixed when the game is made.
const clockFile = ".tw-clock"

const pinPrefix = "pin "

func readClock(gameDir string) string {
	b, _ := os.ReadFile(filepath.Join(gameDir, clockFile))
	return strings.TrimSpace(string(b))
}

// DayOffset is how many days the game's calendar runs ahead of the
// host's, in the game's era (Era; HostOffset counts both). For a pinned
// calendar it is the pinned day's distance from the host's today (0 if
// the pin is in the past).
func DayOffset(gameDir string) int {
	if day, ok := PinnedDay(gameDir); ok {
		return max(daysBetween(hostNow(gameDir), day), 0)
	}
	n, _ := strconv.Atoi(readClock(gameDir))
	return max(n, 0)
}

func setDayOffset(gameDir string, days int) error {
	if days == 0 {
		err := os.Remove(filepath.Join(gameDir, clockFile))
		if errors.Is(err, fs.ErrNotExist) {
			err = nil
		}
		return err
	}
	return os.WriteFile(filepath.Join(gameDir, clockFile), []byte(fmt.Sprintf("%d\n", days)), 0o644)
}

// A host that runs the game's days itself, rather than letting the
// host's midnight turn them (a server whose day ends when every player
// is done), pins the calendar: the game's date stays on the pinned day,
// whatever the host's date, until the host pins the next one. The time
// of day still follows the host's clock.

// PinnedDay is the game's pinned date, if its calendar is pinned.
func PinnedDay(gameDir string) (time.Time, bool) {
	c := readClock(gameDir)
	if !strings.HasPrefix(c, pinPrefix) {
		return time.Time{}, false
	}
	t, err := time.ParseInLocation("2006-01-02", strings.TrimPrefix(c, pinPrefix), time.Local)
	return t, err == nil
}

// PinCalendar pins the game's date to day. Pinning an earlier day than
// the game's own is allowed but turns its calendar back, which the
// game may take badly: move pins forward.
func PinCalendar(gameDir string, day time.Time) error {
	return os.WriteFile(filepath.Join(gameDir, clockFile),
		[]byte(pinPrefix+day.Format("2006-01-02")+"\n"), 0o644)
}

// UnpinCalendar lets the host's calendar turn the game's days again,
// without turning the game's date back: a pin ahead of the host's
// today becomes that many days of offset. A pin in the past moves the
// game on to today, and CatchUp runs the days between.
func UnpinCalendar(gameDir string) error {
	if _, ok := PinnedDay(gameDir); !ok {
		return nil
	}
	return setDayOffset(gameDir, DayOffset(gameDir))
}

// GameNow is the time on the game's calendar.
func GameNow(gameDir string) time.Time {
	now := hostNow(gameDir)
	if day, ok := PinnedDay(gameDir); ok {
		return time.Date(day.Year(), day.Month(), day.Day(),
			now.Hour(), now.Minute(), now.Second(), now.Nanosecond(), time.Local)
	}
	return now.AddDate(0, 0, DayOffset(gameDir))
}

// now is the time on s's game's calendar: GameNow, or the past day
// CatchUp is running maintenance for.
func (s *Session) now() time.Time {
	if !s.asOf.IsZero() {
		return s.asOf
	}
	return GameNow(s.GameDir)
}

// NextDay moves the game's calendar on a day and runs that day's
// maintenance (the game's own, then the sysop's add-ons), as the BBS's
// nightly event would have: the player comes back to a new day. In
// TradeWars 1.03 it is the date that gives a trader fresh turns (the
// game compares it with the day they were last on when they enter),
// not the maintenance. Call it holding the game's lock (Lock), with the
// player out of the game; status receives progress messages.
func (s *Session) NextDay(status func(string)) error {
	if s.othersOn() {
		return errors.New("other players are on this game; the day can't change under them")
	}
	var err error
	if day, ok := PinnedDay(s.GameDir); ok {
		err = PinCalendar(s.GameDir, day.AddDate(0, 0, 1))
	} else {
		err = setDayOffset(s.GameDir, DayOffset(s.GameDir)+1)
	}
	if err != nil {
		return err
	}
	status("It is now " + s.now().Format("Monday, January 2, 2006") + " in this game.")
	return s.Prepare(status)
}
