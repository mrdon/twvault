package game

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/internal/term"
	"github.com/mrdon/twvault/internal/w32"
)

// TWGS-era TradeWars 2002 (v3.10 on) is a set of 32-bit Windows programs
// that TWGS, the TradeWars Game Server, starts once per player connection
// and per sysop job. twvault runs them on its own Windows machine
// (internal/w32), which also stands in for TWGS: it builds the command
// line TWGS would and replaces TWGSGate.dll, the game's link to the server.

// twgsDataDir is the game's data directory: TWGS's game slot A.
const twgsDataDir = "GAMEA"

// siteEnv names the environment variable with the site name the game shows
// as "Registered to" (TWGS passes its registered name as SITE=).
const siteEnv = "TWVAULT_SITE"

// twgsEscape encodes a command-line value as TWGS does (%XX).
func twgsEscape(v string) string {
	var b strings.Builder
	for _, c := range []byte(v) {
		if c <= ' ' || c == '%' || c == ':' || c == '\\' || c >= 0x7f {
			fmt.Fprintf(&b, "%%%02X", c)
		} else {
			b.WriteByte(c)
		}
	}
	return b.String()
}

// win32CmdLine is the command line TWGS gives the game's programs. user,
// for a player, is the name to log in as: TWGS passes its RLogin user as
// TWUSER=, and the game then skips its own name prompt.
func win32CmdLine(exe string, sysop bool, user string) string {
	site := os.Getenv(siteEnv)
	if site == "" {
		site = "twvault"
	}
	cmd := fmt.Sprintf(`"%s\%s" TW3 SITE=%s DATA=%s CPU=80 `, w32.WinGameDir, strings.ToUpper(exe),
		twgsEscape(site), twgsEscape(w32.WinGameDir+`\`+twgsDataDir))
	if sysop {
		return cmd + " SYSOP GLOBALIP=00000000 "
	}
	if user != "" {
		cmd += "TWUSER=" + twgsEscape(user) + " "
	}
	return cmd + "IP=00000000 "
}

// runWin32 runs exe in the game directory on the Windows machine. With
// sysop unset it is the player's session: s.Out and s.In are connected
// through the gate, and closing s.In hangs up. A sysop job gets keys, each
// typed once the program is idle, and its output goes to s.Screen.
func (s *Session) runWin32(exe string, sysop bool, keys []string) error {
	path, err := findFold(s.GameDir, exe)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(s.GameDir, twgsDataDir), 0o755); err != nil {
		return err
	}
	m := w32.NewMachine(nil)
	m.Root = s.GameDir
	m.CmdLine = win32CmdLine(exe, sysop, s.Caller.Name)
	if sysop {
		// Nobody is at the keyboard: give up on a program that waits
		// for keys nobody will type (about unattendedInputTimeout).
		m.MaxIdle = int(unattendedInputTimeout / (50 * time.Millisecond))
		m.Gate.Keys = keys
		if s.Screen != nil {
			f := term.NewFilter()
			m.Gate.OnOutput = func(t string) { s.Screen.Write(f.Write([]byte(t))) }
		}
	} else {
		m.MaxIdle = 1 << 30 // waiting for the player is normal
		out := s.Out
		if out == nil {
			out = io.Discard
		}
		m.Gate.OnOutput = func(t string) { io.WriteString(out, t) }
		if s.In != nil {
			done := make(chan struct{})
			defer close(done)
			go func() {
				for {
					select {
					case <-done:
						return
					case <-s.In.Notify():
					}
					if b := s.In.TakeBytes(); len(b) > 0 {
						m.Gate.Type(b)
					}
					if s.In.Closed() {
						// Carrier dropped: the gate tells the game, which
						// saves, logs the player out and exits.
						m.Gate.HangUp()
						return
					}
				}
			}()
		}
	}
	log.Info("running win32 program", "exe", exe, "sysop", sysop)
	err = m.Start(path, 0)
	m.FlushViews()
	var stop *w32.Stop
	if errors.As(err, &stop) && stop.Exited {
		if stop.Code != 0 {
			return &ExitError{Exe: exe, Code: byte(stop.Code)}
		}
		return nil
	}
	if err != nil {
		return fmt.Errorf("%s: %w", exe, err)
	}
	return nil
}

// localWin32 runs a sysop Step on the Windows machine.
func (s *Session) localWin32(st Step) error {
	var keys []string
	for _, k := range st.Keys {
		keys = append(keys, string(k))
	}
	return s.runWin32(st.Exe, true, keys)
}

// findFold finds name in dir ignoring case, as Windows would.
func findFold(dir, name string) (string, error) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	for _, e := range ents {
		if strings.EqualFold(e.Name(), name) {
			return filepath.Join(dir, e.Name()), nil
		}
	}
	return "", fmt.Errorf("%s not found in %s", name, dir)
}
