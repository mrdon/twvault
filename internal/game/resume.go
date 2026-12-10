package game

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/mrdon/twvault/internal/dos"
	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/internal/replay"
)

// Resume carries on a recorded session that was suspended (or cut off)
// part way, e.g. by a server restart: Run restores the recording's
// snapshot, replays its journal headless to where it stopped, then goes
// live, recording on, so the player can carry on where they were. See
// docs/replay.md, "Resuming a run".
type Resume struct {
	// From is the suspended session's recording. Session.Record must be
	// another file: the resumed recording (From's journal, then the live
	// run) is written there.
	From *replay.Reader
	// CatchUp, if set, gets the game's output while the journal is
	// replayed (a screen model, to repaint the player's terminal from);
	// Session.Out gets it once live.
	CatchUp io.Writer
	// Live, if set, is called on the machine's goroutine when the
	// session goes live, with how long catching up took.
	Live func(m *dos.Machine, took time.Duration)
}

// errResumeHelper: a helper's PC is not recorded, so a session played
// through one cannot be rebuilt.
var errResumeHelper = errors.New("a session played through a helper cannot be resumed")

// resume is Run for a session with Resume set.
func (s *Session) resume() error {
	rs := s.Resume
	r := rs.From
	h := r.Header()
	switch {
	case s.Helper != nil:
		return errResumeHelper
	case s.Record == "":
		return errors.New("resuming needs Record, for the resumed recording")
	case h.Version != s.Version.ID || !strings.EqualFold(h.Exe, s.Version.Exe):
		return fmt.Errorf("the recording is of %s (%s), not %s", h.Version, h.Exe, s.Version.ID)
	}
	s.Caller.Name, s.Caller.Node = h.Player, h.Node
	if err := r.Restore(s.GameDir); err != nil {
		return err
	}
	w, err := replay.CreateFrom(s.Record, r)
	if err != nil {
		return fmt.Errorf("record: %w", err)
	}
	defer func() {
		if err := w.Close(); err != nil {
			log.Error("closing the recording", "err", err)
		}
	}()
	out := s.Out
	sw := &switchWriter{w: rs.CatchUp}
	if sw.w == nil {
		sw.w = io.Discard
	}
	s.Out = sw
	defer func() { s.Out = out }()
	// Catch up at full speed: MaxBusy (set by Started) holds the game
	// back only once it is live.
	started := s.Started
	defer func() { s.Started = started }()
	var busy float64
	s.Started = func(m *dos.Machine) {
		if started != nil {
			started(m)
		}
		busy, m.MaxBusy = m.MaxBusy, 0
	}
	begun := time.Now()
	err = s.runDOS(launch{Exe: h.Exe, Tail: h.Tail, Path: h.Path, Env: h.Env}, func(m *dos.Machine) {
		m.Replay(replay.Tee(r, w), h.Start)
		m.ReplayDone = func() {
			sw.w = out
			if err := w.Live(); err != nil {
				log.Error("resumed recording", "err", err)
			}
			m.MaxBusy = busy
			m.GoLiveRecording(w, s.now())
			if rs.Live != nil {
				rs.Live(m, time.Since(begun))
			}
		}
	})
	if err == nil && !s.othersOn() {
		s.runMods(sessionHook, nil) // as Run does after the game
	}
	return err
}

// switchWriter passes writes to w, which the machine's goroutine
// changes when a resumed session goes live; only that goroutine writes.
type switchWriter struct{ w io.Writer }

func (s *switchWriter) Write(p []byte) (int, error) { return s.w.Write(p) }
