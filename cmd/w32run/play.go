package main

import (
	"os"
	"time"

	"golang.org/x/term"

	twterm "github.com/mrdon/twvault/internal/term"
	"github.com/mrdon/twvault/internal/w32"
)

// startPlay connects the game to this terminal: raw keys in, CP437 ANSI out.
// It returns a function that restores the terminal.
func startPlay(m *w32.Machine) func() {
	m.MaxIdle = 1 << 30 // waiting for the player is normal
	filter := twterm.NewFilter()
	m.Gate.OnOutput = func(s string) { os.Stdout.Write(filter.Write([]byte(s))) }

	restore := func() {}
	if term.IsTerminal(int(os.Stdin.Fd())) {
		if st, err := term.MakeRaw(int(os.Stdin.Fd())); err == nil {
			restore = func() { term.Restore(int(os.Stdin.Fd()), st) }
		}
	}
	go func() {
		buf := make([]byte, 256)
		for {
			n, err := os.Stdin.Read(buf)
			if err != nil {
				m.Stop("input closed")
				return
			}
			keys := buf[:n]
			for i, b := range keys {
				switch b {
				case 0x1d: // Ctrl-]: hang up; the game saves and exits by itself
					m.Gate.HangUp()
					m.Deadline(20 * time.Second) // in case it doesn't
					return
				case 0x7f: // terminals send DEL for Backspace; DOS-era games want BS
					keys[i] = 0x08
				}
			}
			m.Gate.Type(append([]byte(nil), keys...))
		}
	}()
	return restore
}
