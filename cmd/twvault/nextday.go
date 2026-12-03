package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/mrdon/twvault/internal/game"
)

// nextDayKey is the "twvault tool" name of the next day: not a program
// of the game's, but the BBS's nightly event, brought forward.
const nextDayKey = "nextday"

// nextDay moves the version's game on to the next day and runs that
// day's maintenance, so the next game starts with fresh turns.
func nextDay(v game.Version, player string) (int, error) {
	if !v.CanNextDay() {
		return 1, fmt.Errorf("%s can't move on to the next day yet", v.Title())
	}
	dirs, err := game.DefaultDirs()
	if err != nil {
		return 1, err
	}
	if !dirs.Installed(v) {
		return 1, errors.New("no game of " + v.Title() + " yet; play it first")
	}
	s := &game.Session{Version: v, GameDir: dirs.GameDir(v), Caller: game.Caller{Name: player, Node: 1}}
	release, err := s.LockTool(game.Tool{Key: nextDayKey})
	if err != nil {
		return 1, err
	}
	defer release()
	if err := s.NextDay(func(msg string) { fmt.Fprintln(os.Stderr, msg) }); err != nil {
		return 1, err
	}
	return 0, nil
}
