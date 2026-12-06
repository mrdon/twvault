//go:build js && wasm

package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"sync"
	"sync/atomic"
	"syscall/js"

	"github.com/mrdon/twvault/internal/dos"
	"github.com/mrdon/twvault/internal/game"
	"github.com/mrdon/twvault/internal/log"
)

// hangupGrace is how long a game gets to save and exit after carrier
// drops before it is stopped, as cmd/twvault does.
const hangupGrace = game.DefaultHangupGrace

// session is the one game being played in this tab.
type session struct {
	hooks js.Value
	in    *dos.Input
	out   *outBuffer
	// screen shows the setup and maintenance programs' local screen.
	screen *setupScreen
	// newUniverse replaces the installed game with a fresh one made by
	// the version's own setup programs (no seed).
	newUniverse bool
	// helper, if set, puts the player at a PC running it (see
	// game.Session.Helper): the terminal shows that PC's screen and
	// input is its keyboard, decoded into BIOS keystrokes by keys.
	helper *game.Helper
	// mods, if not nil, are the sysop add-ons to set on the game.
	mods []string
	// nextDay moves the game on a day before the player joins.
	nextDay bool
	keys    *keyFeed
	// hangUp drops the game's carrier (see game.Start).
	ctx    context.Context
	hangUp context.CancelFunc

	mu      sync.Mutex
	machine *dos.Machine
	sysop   bool // machine is a setup/maintenance program, not the game
}

// setupScreen passes a rendered local screen on, noting that one was
// drawn.
type setupScreen struct {
	*outBuffer
	used atomic.Bool
}

func (w *setupScreen) Write(p []byte) (int, error) {
	w.used.Store(true)
	return w.outBuffer.Write(p)
}

var (
	curMu sync.Mutex
	cur   *session
)

// startOpts are a game's options from tw.start.
type startOpts struct {
	newUniverse, nextDay bool
	helper               string
	mods                 []string
}

// start launches a version in its own goroutine; progress and output go
// to hooks. With newUniverse the game is reinstalled and set up afresh.
func start(id, name string, hooks js.Value, o startOpts) error {
	helperID, mods := o.helper, o.mods
	v, err := game.Lookup(id)
	if err != nil {
		return err
	}
	var helper *game.Helper
	if helperID != "" {
		h, err := game.LookupHelper(helperID)
		if err != nil {
			return err
		}
		if !h.WorksWith(v) {
			return errors.New(h.Name + " does not work with " + v.Title())
		}
		helper = &h
	}
	if _, err := game.CheckMods(v, mods); err != nil {
		return err
	}
	if name == "" {
		name = "Player"
	}
	curMu.Lock()
	defer curMu.Unlock()
	if cur != nil {
		return errors.New("a game is already running")
	}
	s := &session{hooks: hooks, in: dos.NewInput(), newUniverse: o.newUniverse, nextDay: o.nextDay, helper: helper, mods: mods}
	s.ctx, s.hangUp = context.WithCancel(context.Background())
	if helper != nil {
		s.keys = newKeyFeed(s.in)
	}
	send := func(text string) { hooks.Call("output", text) }
	s.out = newOutBuffer(send)
	s.screen = &setupScreen{outBuffer: newRawBuffer(send)}
	cur = s
	go s.run(v, name)
	return nil
}

func (s *session) run(v game.Version, name string) {
	err := s.play(v, name)
	s.hangUp() // releases the context
	s.out.Flush()
	curMu.Lock()
	cur = nil
	curMu.Unlock()
	if err != nil {
		log.Error("game ended with error", "version", v.ID, "err", err)
		s.hooks.Call("exit", err.Error())
		return
	}
	log.Info("game ended", "version", v.ID)
	s.hooks.Call("exit", js.Null())
}

// play does what cmd/twvault does: install on first use (from a seed if
// there is one), lock, run first-use setup and daily maintenance showing
// their screen (moving the game on a day first, if asked), then attach
// the player.
func (s *session) play(v game.Version, name string) error {
	dirs := game.Dirs{Data: dataDir}
	gs := &game.Session{
		Version: v,
		GameDir: dirs.GameDir(v),
		Caller:  game.Caller{Name: name, Node: 1},
		In:      s.in,
		Started: s.setMachine,
	}
	release, err := gs.Lock()
	if err != nil {
		return err
	}
	defer release()
	if s.newUniverse && dirs.Installed(v) {
		s.status("Clearing the old game...")
		if err := os.RemoveAll(gs.GameDir); err != nil {
			return err
		}
	}
	if !dirs.Installed(v) {
		if err := dirs.Install(v, s.status); err != nil {
			return err
		}
		if v.HasSetup() && !s.newUniverse {
			s.useSeed(gs)
		}
	}
	if s.mods != nil {
		if err := gs.SetMods(s.mods, s.status); err != nil {
			return err
		}
	}
	if err := s.prepare(gs); err != nil {
		if s.in.Closed() && errors.Is(err, dos.ErrStopped) {
			return nil // hung up during setup
		}
		return err
	}
	if s.in.Closed() {
		return nil
	}
	s.status("")
	gs.Out = s.out
	if s.helper != nil {
		if err := s.installHelper(dirs); err != nil {
			return err
		}
		gs.Helper, gs.HelperDir = s.helper, dirs.HelperDir(*s.helper)
		gs.Out = s.screen // the helper PC's screen, already rendered
		defer func() {
			s.screen.Write([]byte(dos.LocalScreenReset + "\x1b[25;1H\r\n"))
			s.screen.Flush()
		}()
	}
	return game.Run(s.ctx, gs, game.Limits{Grace: hangupGrace})
}

// prepare runs Prepare (or NextDay) with the sysop programs' screen on
// the terminal, cleared again for the game afterwards.
func (s *session) prepare(gs *game.Session) error {
	s.mu.Lock()
	s.sysop = true
	s.mu.Unlock()
	gs.Screen = s.screen
	run := gs.Prepare
	if s.nextDay {
		run = gs.NextDay
	}
	err := run(s.status)
	gs.Screen = nil
	s.mu.Lock()
	s.sysop, s.machine = false, nil
	s.mu.Unlock()
	if s.screen.used.Load() {
		// Clear it for the game, or leave it up below a stopped program.
		end := "\x1b[2J\x1b[H"
		if err != nil {
			end = "\x1b[25;1H\r\n"
		}
		s.screen.Write([]byte(dos.LocalScreenReset + end))
	}
	s.screen.Flush()
	return err
}

// installHelper unpacks and sets up the helper, if not done yet.
func (s *session) installHelper(dirs game.Dirs) error {
	s.mu.Lock()
	s.sysop = true
	s.mu.Unlock()
	// Setup answers the helper's questions itself: show the status line,
	// not its screens flashing by.
	err := dirs.InstallHelper(*s.helper, s.status, nil)
	s.mu.Lock()
	s.sysop, s.machine = false, nil
	s.mu.Unlock()
	s.status("")
	return err
}

func (s *session) status(msg string) {
	log.Info("status", "msg", msg)
	s.hooks.Call("status", msg)
}

func (s *session) setMachine(m *dos.Machine) {
	s.mu.Lock()
	s.machine = m
	stop := s.sysop && s.in.Closed()
	s.mu.Unlock()
	if stop {
		m.Stop() // hung up between setup programs
	}
}

func current() *session {
	curMu.Lock()
	defer curMu.Unlock()
	return cur
}

// input queues the player's keystrokes. Like cmd/tw's readKeys, terminal
// Delete (what xterm.js sends for Backspace) becomes DOS backspace.
func input(p []byte) {
	s := current()
	if s == nil {
		return
	}
	if s.keys != nil {
		s.keys.feed(p)
		return
	}
	s.in.Write(bytes.ReplaceAll(p, []byte{0x7f}, []byte{0x08}))
}

// hangUp drops carrier: the input closes and the game saves and exits as
// if a BBS caller had disconnected; game.Run stops one that doesn't after
// hangupGrace. A setup or maintenance program (which has no caller to
// lose) is stopped at once; it runs again next time.
func hangUp() {
	s := current()
	if s == nil {
		return
	}
	log.Info("hanging up")
	s.in.Close()
	s.mu.Lock()
	m, sysop := s.machine, s.sysop
	s.mu.Unlock()
	if sysop {
		if m != nil {
			log.Info("stopping sysop program")
			m.Stop()
		}
		return
	}
	s.hangUp()
}
