package game

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/mrdon/twvault/internal/dos"
	"github.com/mrdon/twvault/internal/log"
)

// Tool is a sysop program (editor, maintenance, universe generator) the
// sysop runs at the BBS machine's own screen and keyboard. Tools are run
// with "twvault tool", never from inside a game session.
type Tool struct {
	Key  string // command-line name, e.g. "edit"
	Name string // description, e.g. "TEDIT game editor"
	Exe  string
	Tail string
	// Interactive tools need the sysop at the keyboard; the others run to
	// completion by themselves.
	Interactive bool
	// Destructive tools destroy the current game (e.g. a new universe).
	Destructive bool
}

// Tool returns the version's tool with the given key (case-insensitive).
func (v Version) Tool(key string) (Tool, error) {
	var keys []string
	for _, t := range v.Tools {
		if strings.EqualFold(t.Key, key) {
			return t, nil
		}
		keys = append(keys, t.Key)
	}
	if len(keys) == 0 {
		return Tool{}, fmt.Errorf("%s has no sysop tools", v.Title())
	}
	return Tool{}, fmt.Errorf("%s has no tool %q (available: %s)", v.Title(), key, strings.Join(keys, ", "))
}

// LockTool claims the game for a sysop tool. Unlike Lock it always locks,
// even for multinode versions: a tool rewrites the game's data files.
func (s *Session) LockTool(t Tool) (release func(), err error) {
	who := fmt.Sprintf("%s\tis running the sysop tool %q on this game right now", s.Caller.Name, t.Key)
	release, err = lockGame(s.GameDir, who)
	if err != nil {
		return nil, fmt.Errorf("can't run %s: %w", t.Key, err)
	}
	return release, nil
}

// SetupForTool runs the version's first-use setup if it hasn't run yet,
// so tools have a game to work on. A tool that is itself the setup
// program (a new universe) skips it.
func (s *Session) SetupForTool(t Tool, status func(string)) error {
	v := s.Version
	if !v.HasSetup() || isStep(t, v.Setup) || s.SetUp() {
		return nil
	}
	status("Setting up a new game (first run only)...")
	return s.runSetup()
}

func isStep(t Tool, steps []Step) bool {
	for _, st := range steps {
		if strings.EqualFold(st.Exe, t.Exe) && st.Tail == t.Tail {
			return true
		}
	}
	return false
}

// RunTool runs a sysop tool with the user as the local sysop: s.Out
// receives the rendered text screen (UTF-8 with 24-bit colour, for a
// modern terminal) and s.In is the PC keyboard (queue keys with
// dos.Input.WriteKeys). started, if set, is given the machine once it is
// loaded, e.g. so the caller can Stop or Repaint it. It returns the tool's
// exit code.
func (s *Session) RunTool(t Tool, started func(*dos.Machine)) (int, error) {
	if s.Version.Win32 {
		code, err := s.runWin32(t.Exe, win32Tool, nil)
		if err == nil && code == 0 {
			s.toolDone(t)
		}
		return code, err
	}
	m := dos.New(s.GameDir, dos.Console{Out: s.Out, In: s.In})
	m.AttachLocalScreen(s.Out)
	if s.Version.CPU386 {
		m.Enable386()
	}
	m.TraceInts = s.TraceInts
	env := []string{"COMSPEC=C:\\COMMAND.COM", `PATH=C:\`, "PROMPT=$P$G"}
	if err := m.Load(`C:\`+t.Exe, t.Tail, env); err != nil {
		return -1, fmt.Errorf("load %s: %w", t.Exe, err)
	}
	if started != nil {
		started(m)
	}
	log.Info("starting sysop tool", "tool", t.Key, "exe", t.Exe, "tail", t.Tail)
	err := m.Run()
	var exit *dos.ErrExit
	if !errors.As(err, &exit) {
		return -1, err
	}
	log.Info("sysop tool exited", "tool", t.Key, "code", exit.Code)
	if exit.Code == 0 {
		s.toolDone(t)
	}
	return int(exit.Code), nil
}

// toolDone keeps the daily-maintenance record in step with a tool that
// did the same job: running the maintenance counts as today's, and a new
// game gets maintenance again before the next play (as after setup).
func (s *Session) toolDone(t Tool) {
	switch v := s.Version; {
	case isStep(t, v.Setup) && v.SetupIsDaily:
		markMaintained(s.GameDir)
	case isStep(t, v.Setup):
		os.Remove(filepath.Join(s.GameDir, lastMaintFile))
	case len(v.Daily) == 1 && isStep(t, v.Daily):
		markMaintained(s.GameDir)
	}
}
