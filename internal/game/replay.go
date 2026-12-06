package game

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/mrdon/twvault/internal/dos"
	"github.com/mrdon/twvault/internal/replay"
)

// BuildVersion is twvault's build version, noted in recordings.
var BuildVersion = "dev"

// record starts s.Record's file for a run started as l: its header and
// the game directory as it is now, just before the program starts (drop
// file written). It returns the journal writer and the start time to
// give the machine.
func (s *Session) record(l launch) (*replay.Writer, time.Time, error) {
	if s.Version.Win32 {
		return nil, time.Time{}, errors.New("recording runs the DOS emulator; " + s.Version.ID + " is Win32")
	}
	start := s.now()
	name, off := start.Zone()
	start = start.In(time.FixedZone(name, off))
	h := replay.Header{
		Twvault: BuildVersion, Game: "tw2002", Version: s.Version.ID,
		Player: s.Caller.Name, Node: s.Caller.Node, Start: start,
		Exe: l.Exe, Tail: l.Tail, Path: l.Path, Env: l.Env,
	}
	w, err := replay.Create(s.Record, h, s.GameDir)
	return w, start, err
}

// ReplayOptions control Replay.
type ReplayOptions struct {
	// Speed paces the replay: 1 at the recorded speed; 0 as fast as it
	// runs.
	Speed float64
	// ToTurn, if set, ends the replay once the event log has written
	// turn ToTurn (needs Session.Events).
	ToTurn int64
	// Fork plays on from where the replay ends (its end, or ToTurn),
	// live, with the session's input: play from here. The game
	// directory is then the fork's.
	Fork bool
	// Live, if set, is called when a fork goes live.
	Live func()
	// Output, if set, gets what the game wrote to the player (as Out
	// does) with when it wrote it: the time on the game's clock since
	// the recording started, which a replay reproduces exactly. Clips
	// and replay viewers pace the screen by it.
	Output func(at time.Duration, p []byte)
	// Patch, if set, changes the restored game directory before the
	// program starts: to see how a recorded run goes with changed game
	// files (a bug fix, say). The run follows the recording until the
	// change makes a difference (a *dos.DivergedError) or the recording
	// ends, where Fork lets it play on live.
	Patch func(dir string) error
}

// ErrReplayEnd is returned by Replay when the replay stopped before the
// game exited (ToTurn, or a recording that ends without the program
// exiting) and did not fork.
var ErrReplayEnd = dos.ErrReplayEnd

// Replay runs a recorded session again in s.GameDir, which must be
// empty: the recording's snapshot is restored there, and the game runs
// on the recording's journal instead of the clock and the keyboard.
// s.Version, Caller and so on are taken from the recording; s.Out,
// s.Events and s.In (for a fork) are used as for Run. A replay that
// stops matching its recording returns a *dos.DivergedError.
func Replay(s *Session, r *replay.Reader, opt ReplayOptions) error {
	v, err := Lookup(r.Header().Version)
	if err != nil {
		return err
	}
	return replayAs(s, r, v, opt)
}

// replayAs is Replay with the recording's version given.
func replayAs(s *Session, r *replay.Reader, v Version, opt ReplayOptions) error {
	h := r.Header()
	if v.Win32 {
		return fmt.Errorf("%s cannot be replayed", v.ID)
	}
	s.Version, s.Caller.Name, s.Caller.Node = v, h.Player, h.Node
	if err := r.Restore(s.GameDir); err != nil {
		return err
	}
	if opt.Patch != nil {
		if err := opt.Patch(s.GameDir); err != nil {
			return err
		}
	}
	if s.In == nil {
		s.In = dos.NewInput()
	}
	if s.Out == nil {
		s.Out = io.Discard
	}
	var mach *dos.Machine
	if opt.Output != nil {
		out := s.Out
		defer func() { s.Out = out }()
		s.Out = timedWriter{out, func(p []byte) {
			var at time.Duration
			if mach != nil {
				at = mach.Now().Sub(h.Start)
			}
			opt.Output(at, p)
		}}
	}
	setup := func(m *dos.Machine) {
		mach = m
		m.Replay(r, h.Start)
		m.ReplaySpeed = opt.Speed
		if opt.Fork {
			m.ReplayDone = func() {
				m.GoLive()
				if opt.Live != nil {
					opt.Live()
				}
			}
		}
		if opt.ToTurn > 0 && s.Events != nil {
			s.Events.OnTurn(func(seq int64) {
				if seq >= opt.ToTurn {
					m.EndReplay()
				}
			})
		}
	}
	defer s.Events.OnTurn(nil)
	if !strings.EqualFold(h.Exe, v.Exe) {
		// A sysop program (setup, maintenance) kept by CrashDirEnv: run
		// on the console as local runs it, which the program can tell.
		return s.execHook(h.Exe, h.Tail, h.Path, false, func(m *dos.Machine) {
			setup(m)
			m.NoMouse = true
			if s.Started != nil {
				s.Started(m)
			}
		}, h.Env...)
	}
	return s.runDOS(launch{Exe: h.Exe, Tail: h.Tail, Path: h.Path, Env: h.Env}, setup)
}

// timedWriter passes writes on to w and to f.
type timedWriter struct {
	w io.Writer
	f func([]byte)
}

func (t timedWriter) Write(p []byte) (int, error) {
	t.f(p)
	return t.w.Write(p)
}
