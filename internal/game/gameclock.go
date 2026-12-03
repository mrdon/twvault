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

// clockFile holds the game's day offset, in the game directory.
const clockFile = ".tw-clock"

// DayOffset is how many days the game's calendar runs ahead of the
// host's.
func DayOffset(gameDir string) int {
	b, err := os.ReadFile(filepath.Join(gameDir, clockFile))
	if err != nil {
		return 0
	}
	n, _ := strconv.Atoi(strings.TrimSpace(string(b)))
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

// GameNow is the time on the game's calendar.
func GameNow(gameDir string) time.Time {
	return time.Now().AddDate(0, 0, DayOffset(gameDir))
}

// now is the time on s's game's calendar: GameNow, or the past day
// CatchUp is running maintenance for.
func (s *Session) now() time.Time {
	if !s.asOf.IsZero() {
		return s.asOf
	}
	return GameNow(s.GameDir)
}

// CanNextDay reports whether NextDay works on v. The Win32 emulator
// reads the host's clock, not the game's.
func (v Version) CanNextDay() bool { return !v.Win32 }

// NextDay moves the game's calendar on a day and runs that day's
// maintenance (the game's own, then the sysop's add-ons), as the BBS's
// nightly event would have: the player comes back to a new day. In
// TradeWars 1.03 it is the date that gives a trader fresh turns (the
// game compares it with the day they were last on when they enter),
// not the maintenance. Call it holding the game's lock (Lock), with the
// player out of the game; status receives progress messages.
func (s *Session) NextDay(status func(string)) error {
	if !s.Version.CanNextDay() {
		return fmt.Errorf("%s can't move on to the next day yet", s.Version.Title())
	}
	if s.othersOn() {
		return errors.New("other players are on this game; the day can't change under them")
	}
	if err := setDayOffset(s.GameDir, DayOffset(s.GameDir)+1); err != nil {
		return err
	}
	status("It is now " + s.now().Format("Monday, January 2, 2006") + " in this game.")
	return s.Prepare(status)
}
