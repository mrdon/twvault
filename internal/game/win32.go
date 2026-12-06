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

// win32CmdLine is the command line TWGS gives the game's programs. site is
// the name TWGS is registered to ("" = unregistered). user, for a player,
// is the name to log in as: TWGS passes its RLogin user as TWUSER=, and
// the game then skips its own name prompt.
func win32CmdLine(exe string, sysop bool, site, user string) string {
	if site == "" {
		site = "Unknown" // what an unregistered TWGS passes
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

// win32Mode is how a Windows program is attached.
type win32Mode int

const (
	// win32Player is the player's session: s.Out and s.In through the
	// gate; closing s.In hangs up.
	win32Player win32Mode = iota
	// win32Job is a sysop program nobody watches (setup, maintenance):
	// scripted keys, each typed once it is idle; output to s.Screen.
	win32Job
	// win32Tool is a sysop program the sysop drives (a tool): s.In and
	// s.Out like a player, output made displayable (CP437 to UTF-8).
	win32Tool
)

// runWin32 runs exe in the game directory on the Windows machine and
// returns its exit code.
func (s *Session) runWin32(exe string, mode win32Mode, keys []string) (int, error) {
	path, err := findFold(s.GameDir, exe)
	if err != nil {
		return -1, err
	}
	if err := os.MkdirAll(filepath.Join(s.GameDir, twgsDataDir), 0o755); err != nil {
		return -1, err
	}
	m := w32.NewMachine(nil)
	m.Root = s.GameDir
	m.SetClock(s.now()) // the game's calendar (see NextDay)
	// TWGS starts its editors and maintenance as SYSOP; the game always
	// gets a player (even when a job types its keys).
	sysop := !strings.EqualFold(exe, s.Version.Exe)
	m.CmdLine = win32CmdLine(exe, sysop, s.Version.Site, s.Caller.Name)
	switch mode {
	case win32Job:
		// Nobody is at the keyboard: give up on a program that waits
		// for keys nobody will type (about unattendedInputTimeout).
		m.MaxIdle = int(unattendedInputTimeout / (50 * time.Millisecond))
		m.Gate.Keys = keys
		m.Gate.KeyDelay = 300 * time.Millisecond
		if s.Screen != nil {
			f := term.NewFilter()
			m.Gate.OnOutput = func(t string) { s.Screen.Write(f.Write([]byte(t))) }
		}
	default:
		m.MaxIdle = 1 << 30 // waiting for the player is normal
		out := s.Out
		if out == nil {
			out = io.Discard
		}
		if mode == win32Tool {
			f := term.NewFilter()
			m.Gate.OnOutput = func(t string) { out.Write(f.Write([]byte(t))) }
		} else {
			m.Gate.OnOutput = func(t string) { io.WriteString(out, t) }
		}
		if s.In != nil {
			done := make(chan struct{})
			defer close(done)
			go s.feedWin32(m, done)
		}
	}
	log.Info("running win32 program", "exe", exe, "mode", mode)
	err = m.Start(path, 0)
	m.FlushViews()
	var stop *w32.Stop
	if errors.As(err, &stop) && stop.Exited {
		return int(stop.Code), nil
	}
	if err != nil {
		return -1, fmt.Errorf("%s: %w", exe, err)
	}
	return 0, nil
}

// feedWin32 passes s.In's keys to the gate until done; closing s.In hangs
// up: the gate tells the program, which saves, logs out and exits.
func (s *Session) feedWin32(m *w32.Machine, done <-chan struct{}) {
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
			m.Gate.HangUp()
			return
		}
	}
}

// ErrNotOnWin32 reports a session option a Win32 game can't honour.
var ErrNotOnWin32 = errors.New("not supported for Win32 (3.x) versions")

// win32Refusal reports the session options that only the DOS machine
// honours, so asking for them on a Win32 game fails instead of quietly
// doing nothing (a --record that writes no file).
func (s *Session) win32Refusal() error {
	var no []string
	if s.Record != "" {
		no = append(no, "recording")
	}
	if s.Events != nil {
		no = append(no, "the event stream")
	}
	if s.Helper != nil {
		no = append(no, "a helper")
	}
	if len(no) == 0 {
		return nil
	}
	return fmt.Errorf("%s: %s: %w", s.Version.ID, strings.Join(no, ", "), ErrNotOnWin32)
}

// exitErr turns a non-zero exit code into an ExitError.
func exitErr(exe string, code int, err error) error {
	if err == nil && code != 0 {
		return &ExitError{Exe: exe, Code: byte(code)}
	}
	return err
}

// localWin32 runs a sysop Step on the Windows machine.
func (s *Session) localWin32(st Step) error {
	var keys []string
	for _, k := range st.Keys {
		keys = append(keys, string(k))
	}
	code, err := s.runWin32(st.Exe, win32Job, keys)
	return exitErr(st.Exe, code, err)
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
