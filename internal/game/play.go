package game

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/mrdon/twvault/internal/dos"
	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/internal/log"
)

// Every front end (the CLI, the browser build, twmp's turns, rivals and
// news) runs a game session the same way: start it, maybe cap its CPU,
// drop the carrier when the player leaves or time runs out, and stop a
// game that doesn't exit soon after. Start is that one way; what differs
// between callers is the Limits they pass, so each difference is a
// visible choice. Setup and maintenance (Prepare, NextDay, CatchUp) and
// the game lock stay with the caller, who decides which it needs.

// DefaultHangupGrace is how long a game gets to save and exit after the
// carrier drops before it is stopped. TradeWars saves the trader and
// exits within a second of losing the caller.
const DefaultHangupGrace = 5 * time.Second

// ErrGraceOver reports a game stopped because it was still running a
// grace period after its carrier dropped. It wraps dos.ErrStopped too.
var ErrGraceOver = errors.New("the game did not exit after the hang-up")

// Limits bound a session run by Start or Run.
type Limits struct {
	// Wall, if set, drops the carrier that long after the run starts.
	// It is also the caller's time online (Caller.Minutes) when that
	// isn't set, so the game's own clock agrees.
	Wall time.Duration
	// MaxBusy is the share of a core the game, and a helper's PC, may
	// use (0: no limit; see dos.Machine.MaxBusy). A Win32 game can't be
	// held to one, so asking for it there is an error.
	MaxBusy float64
	// Grace is how long the game has to exit after the carrier drops
	// before it is stopped (0: DefaultHangupGrace). A Win32 game hears
	// the hang-up but can't be stopped.
	Grace time.Duration
}

// Play is a session started by Start.
type Play struct {
	in    *dos.Input // the player's keyboard, captured before Run swaps it for a helper
	grace time.Duration
	done  chan struct{}
	err   error

	mu      sync.Mutex
	game    *dos.Machine
	hungUp  bool
	stopNow bool // stop the game as soon as it starts
	late    bool // stopped by the grace period
	ended   bool
	timer   *time.Timer
}

// Run runs s under lim until the game exits (see Start).
func Run(ctx context.Context, s *Session, lim Limits) error {
	return Start(ctx, s, lim).Wait()
}

// Start runs s.Run in the background under lim. ctx ending hangs up
// (see Play.Hangup). s.Started still gets the game's machine, after
// MaxBusy is set on it; s must not be touched until Wait returns. The
// event stream made by PipeEvents is closed when the game ends.
func Start(ctx context.Context, s *Session, lim Limits) *Play {
	p := &Play{in: s.In, grace: lim.Grace, done: make(chan struct{})}
	if p.grace <= 0 {
		p.grace = DefaultHangupGrace
	}
	var cancel context.CancelFunc
	if lim.Wall > 0 {
		ctx, cancel = context.WithTimeout(ctx, lim.Wall)
	} else {
		ctx, cancel = context.WithCancel(ctx)
	}
	if lim.Wall > 0 && s.Caller.Minutes == 0 {
		s.Caller.Minutes = int(lim.Wall / time.Minute)
	}
	started, helperStarted := s.Started, s.HelperStarted
	s.Started = func(m *dos.Machine) {
		m.MaxBusy = lim.MaxBusy
		p.setGame(m)
		if started != nil {
			started(m)
		}
	}
	s.HelperStarted = func(m *dos.Machine) {
		m.MaxBusy = lim.MaxBusy
		if helperStarted != nil {
			helperStarted(m)
		}
	}
	go func() {
		select {
		case <-ctx.Done():
			p.Hangup()
		case <-p.done:
		}
	}()
	go func() {
		var err error
		if s.Version.Win32 && lim.MaxBusy > 0 {
			err = fmt.Errorf("%s is a Win32 game: its CPU share can't be limited", s.Version.ID)
		} else {
			err = s.Run()
		}
		s.Started, s.HelperStarted = started, helperStarted
		cancel()
		if pw := s.pipe; pw != nil {
			s.Events.Close()
			pw.Close()
			s.pipe = nil
		}
		p.mu.Lock()
		p.ended = true
		if p.timer != nil {
			p.timer.Stop()
		}
		if p.late && errors.Is(err, dos.ErrStopped) {
			err = fmt.Errorf("%w within %v: %w", ErrGraceOver, p.grace, err)
		}
		p.mu.Unlock()
		p.err = err
		close(p.done)
	}()
	return p
}

// Wait blocks until the game has ended and returns how it ended.
func (p *Play) Wait() error {
	<-p.done
	return p.err
}

// Machine is the game's machine once it has started (nil before, and
// for a Win32 game), e.g. for its CPU time.
func (p *Play) Machine() *dos.Machine {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.game
}

// Hangup drops the carrier: the game sees the caller gone, as on a BBS,
// and saves and exits. If it is still running after the grace period it
// is stopped. Calling it again, or after the game ended, does nothing.
func (p *Play) Hangup() {
	p.mu.Lock()
	if p.hungUp || p.ended {
		p.mu.Unlock()
		return
	}
	p.hungUp = true
	p.timer = time.AfterFunc(p.grace, p.graceOver)
	p.mu.Unlock()
	if p.in != nil {
		p.in.Close()
	}
}

// Stop stops the game now, without its grace period, and drops the
// carrier: for a session whose files nobody keeps (a throwaway copy).
func (p *Play) Stop() {
	p.mu.Lock()
	p.stopNow = true
	m := p.game
	p.mu.Unlock()
	if m != nil {
		m.Stop()
	}
	if p.in != nil {
		p.in.Close()
	}
}

func (p *Play) graceOver() {
	p.mu.Lock()
	if p.ended {
		p.mu.Unlock()
		return
	}
	p.stopNow, p.late = true, true
	m := p.game
	p.mu.Unlock()
	if m != nil {
		log.Warn("game did not exit after hang-up; stopping", "grace", p.grace)
		m.Stop()
	}
}

func (p *Play) setGame(m *dos.Machine) {
	p.mu.Lock()
	p.game = m
	stop := p.stopNow
	p.mu.Unlock()
	if stop {
		m.Stop()
	}
}

// PipeEvents makes the game's event stream (see package events) with
// opts, and returns it to read as it is written. Start closes it, ending
// the reader, when the game ends; the caller must keep reading until
// then, or the game blocks writing.
func (s *Session) PipeEvents(opts events.Options) io.Reader {
	pr, pw := io.Pipe()
	s.Events = events.New(pw, opts)
	s.pipe = pw
	return pr
}
