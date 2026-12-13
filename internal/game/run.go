package game

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mrdon/twvault/internal/dos"
	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/internal/log"
)

// Session is one player connection running the game.
type Session struct {
	Version Version
	GameDir string
	Caller  Caller
	Out     io.Writer
	In      *dos.Input
	// TraceInts logs every DOS/BIOS call (needs debug logging).
	TraceInts bool
	// Started, if set, is given each machine before it starts: the
	// game's in Run, and every sysop program's in Prepare, e.g. so the
	// caller can Stop it. DOS versions only: a Win32 game runs on
	// another machine (internal/w32), and its programs aren't given.
	Started func(*dos.Machine)
	// Screen, if set, shows the local screen of the sysop programs
	// Prepare runs (setup, maintenance) as they run, rendered as for
	// RunTool (UTF-8 with 24-bit colour; end with dos.LocalScreenReset).
	Screen io.Writer
	// Events, if set, gets the game's event stream (see package events):
	// what the player sent and saw, turn by turn, and the game's file
	// I/O. Setup and maintenance programs are not included.
	Events *events.Log
	// Record, if set, is a file to record the game run into (setup and
	// maintenance are not included), so it can be replayed exactly; see
	// docs/replay.md and Replay.
	Record string
	// Resume, if set, makes Run carry on a suspended session from its
	// recording instead of starting the game (resume.go).
	Resume *Resume
	// Helper, if set, puts the player at a PC running this terminal
	// program (installed in HelperDir), wired to the game by null modem;
	// see runWithHelper. Out and In are then the PC's screen and keyboard.
	Helper    *Helper
	HelperDir string
	// HelperStarted, if set, is given the helper's machine before it starts.
	HelperStarted func(*dos.Machine)

	// pipe is the writing end of the event stream PipeEvents made.
	pipe *io.PipeWriter
	// nodes is the session's hold on a multi-node game (see Lock).
	nodes *nodeLock
	// asOf, if set, is the game's date while CatchUp runs a past day.
	asOf time.Time
}

func nodeDirName(node int) string { return fmt.Sprintf("NODE%d", node) }

// Lock claims the game for this session; callers hold it across Prepare
// and Run. Single-node versions allow one player at a time, and so do
// multi-node versions where other processes can't see the game's file
// locks (dos.LocksSpanProcesses).
//
// Otherwise a multi-node version takes players together, each on its own
// node: Caller.Node if set, else the lowest free one, which Lock stores
// in Caller.Node. Setup and daily maintenance only run for a player who
// finds nobody else on (see Prepare), and a sysop tool waits for every
// player to leave.
func (s *Session) Lock() (release func(), err error) {
	if !s.multiplayer() {
		return lockGame(s.GameDir, s.Caller.Name)
	}
	l, node, err := lockNode(s.GameDir, s.Caller.Name, s.Caller.Node)
	if err != nil {
		return nil, err
	}
	s.nodes, s.Caller.Node = l, node
	return func() {
		l.release()
		s.nodes = nil
	}, nil
}

// multiplayer reports whether players may run the game together.
func (s *Session) multiplayer() bool { return s.Version.Multinode && dos.LocksSpanProcesses }

// othersOn reports whether this session shares a multi-node game with
// other players, so it must not run setup or maintenance.
func (s *Session) othersOn() bool { return s.nodes != nil && !s.nodes.alone }

// Run starts the game for the caller and blocks until it exits.
func (s *Session) Run() error {
	if s.Version.Win32 {
		if err := s.win32Refusal(); err != nil {
			return err
		}
		code, err := s.runWin32(s.Version.Exe, win32Player, nil)
		return exitErr(s.Version.Exe, code, err)
	}
	if s.Resume != nil {
		return s.resume()
	}
	if s.Caller.Node < 1 {
		s.Caller.Node = 1
	}
	if s.Caller.Minutes == 0 {
		s.Caller.Minutes = 120
	}
	if s.nodes != nil {
		// Setup and maintenance are done: let the other players in.
		if err := s.nodes.share(); err != nil {
			return err
		}
	}
	node := nodeDirName(s.Caller.Node)
	nodeDir := filepath.Join(s.GameDir, node)
	if err := os.MkdirAll(nodeDir, 0o755); err != nil {
		return err
	}
	if s.Caller.Baud == 0 {
		s.Caller.Baud = s.Version.Baud
	}
	dropDir, dosDrop := nodeDir, `C:\`+node+`\`
	if s.Version.DropInGameDir {
		dropDir, dosDrop = s.GameDir, `C:\`
	}
	c := s.Caller
	c.Now = s.now()
	dropName, err := writeDropFile(s.Version.DropFile, dropDir, c)
	if err != nil {
		return err
	}
	if s.Version.BeforeRun != nil {
		if err := s.Version.BeforeRun(s.GameDir, s.Caller.Node); err != nil {
			return err
		}
	}
	dosNode := `C:\` + node
	r := strings.NewReplacer(
		"{node}", fmt.Sprint(s.Caller.Node),
		"{nodedir}", dosNode,
		"{drop}", dosDrop+dropName,
	)
	var env []string
	for _, e := range s.Version.Env {
		env = append(env, r.Replace(e))
	}
	l := launch{Exe: s.Version.Exe, Tail: r.Replace(s.Version.Tail), Path: dosNode, Env: env}
	if s.Helper != nil {
		if err := s.helperReady(); err != nil {
			return err
		}
		err = s.runWithHelper(func() error { return s.runGame(l) })
	} else {
		err = s.runGame(l)
	}
	if err == nil && !s.othersOn() {
		// As the BBS ran the lines after the door in its batch file. A
		// failing mod is logged; the player's session went fine.
		s.runMods(sessionHook, nil)
	}
	return err
}

// runGame runs the game's program, recording it if asked.
func (s *Session) runGame(l launch) error {
	if s.Record != "" {
		w, start, err := s.record(l)
		if err != nil {
			return fmt.Errorf("record: %w", err)
		}
		defer func() {
			if err := w.Close(); err != nil {
				log.Error("closing the recording", "err", err)
			}
		}()
		return s.runDOS(l, func(m *dos.Machine) { m.Record(w, start) })
	}
	return s.runDOS(l, nil)
}

// launch is how the game's DOS program is started.
type launch struct {
	Exe, Tail, Path string
	Env             []string
}

// runDOS runs the game's program, with setup (if set) configuring the
// machine first, and the event log wired in.
func (s *Session) runDOS(l launch, setup func(*dos.Machine)) error {
	started := func(m *dos.Machine) {
		if setup != nil {
			setup(m)
		}
		if s.Started != nil {
			s.Started(m)
		}
	}
	if ev := s.Events; ev != nil {
		out := s.Out
		defer func() { s.Out = out }()
		s.Out = io.MultiWriter(out, eventWriter{ev})
		s.In.SetTap(ev.Keys)
		defer s.In.SetTap(nil)
		// Sends from a helper are typed into the same queue as the
		// player's keys, so the tap records them like the player's.
		in := s.In
		ev.SetInput(func(p []byte) { in.Write(p) })
		defer ev.SetInput(nil)
		ev.SetWake(in.Wake)
		defer ev.SetWake(nil)
		inner := started
		started = func(m *dos.Machine) {
			m.Events = ev
			// Turns are cut by the game's clock, which a replay
			// reproduces, not the host's.
			ev.SetClock(m.Now)
			inner(m)
		}
		ev.Start(events.Session{Version: s.Version.ID, Player: s.Caller.Name, Dir: s.GameDir}, s.Caller.Node)
		defer ev.Exit()
	}
	if s.Version.WWIVCodes {
		out := s.Out
		defer func() { s.Out = out }()
		s.Out = newWWIVWriter(out)
	}
	serial := s.Version.IO != IOStdio && s.Version.IO != IOScreen
	return s.execHook(l.Exe, l.Tail, l.Path, serial, started, l.Env...)
}

// eventWriter passes what the game sends the player to an event log.
type eventWriter struct{ l *events.Log }

func (w eventWriter) Write(p []byte) (int, error) {
	w.l.Output(p)
	return len(p), nil
}

// ExitError reports a program that exited with a non-zero code.
type ExitError struct {
	Exe  string
	Code byte
}

func (e *ExitError) Error() string { return fmt.Sprintf("%s exited with code %d", e.Exe, e.Code) }

// exec runs one DOS program to completion.
func (s *Session) exec(exe, tail, path string, serial bool) error {
	return s.execHook(exe, tail, path, serial, nil)
}

// execHook is exec with a hook that may configure the machine before it
// runs, and extra environment variables (NAME=value).
func (s *Session) execHook(exe, tail, path string, serial bool, hook func(*dos.Machine), extraEnv ...string) error {
	m := s.newMachine()
	if serial {
		if s.Version.IO == IOFossil {
			m.AttachFossil()
		} else {
			m.AttachSerial()
		}
	} else {
		m.HangupExit = true // console I/O is the remote link: no carrier line
		if s.Version.IO == IOScreen {
			m.EnableScreenScrape()
		}
	}
	if hook != nil {
		hook(m)
	}
	keep := s.keepCrashes(exe, tail, path, extraEnv, m)
	if err := m.Load(`C:\`+exe, tail, dosEnv(path, extraEnv...)); err != nil {
		keep.done(s, exe, 0, nil)
		return fmt.Errorf("load %s: %w", exe, err)
	}
	log.Info("starting program", "exe", exe, "tail", tail, "node", s.Caller.Node)
	code, err := runToExit(m)
	keep.done(s, exe, code, err)
	if err != nil {
		return err
	}
	log.Info("program exited", "exe", exe, "code", code, "instructions", m.CPU.Cycles)
	if code != 0 {
		return &ExitError{Exe: exe, Code: code}
	}
	return nil
}

// newMachine is a DOS machine on the game directory set up as every
// program run on this game sees it, the game and sysop tools alike.
func (s *Session) newMachine() *dos.Machine {
	m := dos.New(s.GameDir, dos.Console{Out: s.Out, In: s.In})
	m.SetClock(s.now()) // the game's calendar (see NextDay)
	// Single-node doors ran on DOS without SHARE.EXE, where sharing modes
	// and record locks are ignored; multinode games relied on SHARE.
	m.Share = s.Version.Multinode
	if s.Version.CPU386 {
		m.Enable386()
	}
	// Some versions rely on memory DOS left uninitialised (see
	// Version.StaleRAM).
	m.StaleRAM = s.Version.StaleRAM
	m.TraceInts = s.TraceInts
	return m
}

// dosEnv is the environment a program starts with.
func dosEnv(path string, extra ...string) []string {
	return append([]string{"COMSPEC=C:\\COMMAND.COM", "PATH=" + path, "PROMPT=$P$G"}, extra...)
}

// runToExit runs m until the program exits and returns its exit code.
func runToExit(m *dos.Machine) (byte, error) {
	err := m.Run()
	var exit *dos.ErrExit
	if errors.As(err, &exit) {
		return exit.Code, nil
	}
	return 0, err
}
