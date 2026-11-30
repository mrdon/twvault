package main

import (
	"io"
	"os"
	"sync/atomic"

	"golang.org/x/term"

	"github.com/mrdon/twvault/internal/dos"
)

// setupScreen is where first-run setup and daily maintenance show their
// own screen while they run, instead of a status line: the terminal, if
// stdout is one big enough for the 80x25 DOS screen (and not --raw).
type setupScreen struct {
	w    io.Writer
	used atomic.Bool
}

func newSetupScreen(raw bool) *setupScreen {
	fd := int(os.Stdout.Fd())
	if raw || !term.IsTerminal(fd) {
		return nil
	}
	if w, h, err := term.GetSize(fd); err != nil || w < 80 || h < 25 {
		return nil
	}
	return &setupScreen{w: os.Stdout}
}

func (s *setupScreen) Write(p []byte) (int, error) {
	s.used.Store(true)
	return s.w.Write(p)
}

// done clears the screen for the game if a program drew on it. A nil
// setupScreen does nothing.
func (s *setupScreen) done() {
	if s != nil && s.used.Load() {
		io.WriteString(s.w, dos.LocalScreenReset+"\x1b[2J\x1b[H")
	}
}
