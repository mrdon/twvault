// Package turns runs a player's turn in a universe: it takes the
// universe's turn lease, restores the latest saved state into a working
// directory, runs the nights the universe missed, plays TradeWars 2002
// for the player on the emulator, and on hang-up saves the game as a new
// write-once snapshot and gives the turn up. See docs/server.md.
package turns

import (
	"context"
	"errors"
	"github.com/mrdon/twvault/twmp/internal/play"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mrdon/twvault/internal/game"
	"github.com/mrdon/twvault/twmp/internal/blob"
	"github.com/mrdon/twvault/twmp/internal/helpers"
	"github.com/mrdon/twvault/twmp/internal/snapshot"
	"github.com/mrdon/twvault/twmp/internal/universes"
)

var (
	// ErrBusy: someone else is taking their turn (or the same player is,
	// in another window).
	ErrBusy = errors.New("someone else is playing this game right now")
	// ErrNotMember: only players who joined the game may play it.
	ErrNotMember = errors.New("you haven't joined this game")
	ErrNotFound  = errors.New("no such game")
	// ErrNotReady: the Big Bang hasn't finished (or failed).
	ErrNotReady = errors.New("this game isn't ready to play")
	// ErrShuttingDown: the server is stopping; try again shortly.
	ErrShuttingDown = errors.New("the server is restarting; try again in a moment")

	// errLostTurn: the lease expired and someone else took it, or the
	// game was deleted. The session's work is not saved.
	errLostTurn = errors.New("the turn was lost")
)

// Defaults for the zero values of Service's knobs.
const (
	DefaultLeaseTTL    = 10 * time.Minute
	DefaultMaxBusy     = 0.5
	DefaultCPUBudget   = 5 * time.Minute
	DefaultIdleTimeout = 15 * time.Minute
	DefaultMaxTurn     = 2 * time.Hour
	DefaultHangupGrace = 5 * time.Second
	// DefaultMaxCatchUp caps the nights run on waking when games are
	// kept forever (retention 0); otherwise retention is the cap.
	DefaultMaxCatchUp = 30
)

// Service opens turns. Fill in Pool, Blobs, Bases and WorkDir; the rest
// have defaults.
type Service struct {
	Pool  *pgxpool.Pool
	Blobs blob.Store
	Bases *snapshot.Bases
	// WorkDir holds the working directories of live turns
	// (<WorkDir>/<universe>/turn-<token>). A cache: the blobs are the
	// durable copy. It may be the universes service's WorkDir.
	WorkDir string
	// Recorder, if set, keeps every turn's recording (see record.go).
	Recorder Recorder
	// Freed, if set, is told when a call has ended and the universe is
	// free again, with who was on (e.g. to email players waiting for
	// it). It must not block.
	Freed func(universeID, userID string)
	// CallEnd, if set, is told of the work after a saved call, for the
	// play and game pages to show: report gets each step
	// (play.StepSaveGame on), end the outcome, once (forwards.Runner).
	CallEnd func(universeID, userID string) (report func(play.ForwardStep), end func(error))
	// Referee, if set, judges each saved turn for the game's wins.
	Referee Referee
	// Rivals, if set, plays the game's computer rivals after each saved
	// turn, while the turn is still held (rivals.go).
	Rivals Rivals
	// Limits gives the retention period, which bounds how many missed
	// nights are run on waking. nil: DefaultMaxCatchUp.
	Limits func(context.Context) (universes.Limits, error)

	// LeaseTTL is how long a turn is held without a refresh. A live
	// session refreshes it every third of that, so after a crash the
	// universe is free again within LeaseTTL.
	LeaseTTL time.Duration
	// Presence, if set, marks this server's leases so that a crash frees
	// them at once (presence.go). nil: they wait out LeaseTTL.
	Presence *Presence
	// MaxBusy is the share of a core each running program may use.
	MaxBusy float64
	// CPUBudget is the CPU time the game may use in one turn before it
	// is stopped as spinning. Waiting for keys doesn't count.
	CPUBudget time.Duration
	// IdleTimeout hangs up a player who types nothing for this long, so
	// one idle window can't hold up everyone's turn.
	IdleTimeout time.Duration
	// MaxTurn is the longest a turn may last; it is also the time left
	// the game is told the caller has.
	MaxTurn time.Duration
	// HangupGrace is how long the game has to exit after the carrier
	// drops before it is stopped.
	HangupGrace time.Duration
	// ResumeWindow is how long a call suspended by Shutdown waits for
	// its player to come back (suspend.go); negative: Shutdown hangs
	// calls up instead.
	ResumeWindow time.Duration

	once    sync.Once
	mu      sync.Mutex
	closing bool // Shutdown was called: no new turns
	live    map[*Turn]bool
	wg      sync.WaitGroup
}

func (s *Service) defaults() {
	if s.LeaseTTL <= 0 {
		s.LeaseTTL = DefaultLeaseTTL
	}
	if s.MaxBusy <= 0 {
		s.MaxBusy = DefaultMaxBusy
	}
	if s.CPUBudget <= 0 {
		s.CPUBudget = DefaultCPUBudget
	}
	if s.IdleTimeout <= 0 {
		s.IdleTimeout = DefaultIdleTimeout
	}
	if s.MaxTurn <= 0 {
		s.MaxTurn = DefaultMaxTurn
	}
	if s.HangupGrace <= 0 {
		s.HangupGrace = DefaultHangupGrace
	}
	if s.ResumeWindow == 0 {
		s.ResumeWindow = DefaultResumeWindow
	}
}

// maxCatchUp is how many missed nights to run at most: the retention
// period in days, since a game idle longer would have been deleted.
func (s *Service) maxCatchUp(ctx context.Context) int {
	if s.Limits == nil {
		return DefaultMaxCatchUp
	}
	lim, err := s.Limits(ctx)
	if err != nil || lim.Retention <= 0 {
		return DefaultMaxCatchUp
	}
	return int(lim.Retention / (24 * time.Hour))
}

// Session is a player's connection to their turn: the game's screen to
// Read, keys to Write, and Hangup to drop the carrier.
type Session interface {
	Read(p []byte) (int, error)
	Write(p []byte) (int, error)
	Hangup()
}

// Open is OpenTurn as a Session.
func (s *Service) Open(ctx context.Context, universeID, userID string) (Session, error) {
	t, err := s.OpenTurn(ctx, universeID, userID)
	if err != nil {
		return nil, err // not a typed nil in the interface
	}
	return t, nil
}

// OpenTurn starts userID's turn in universeID: it takes the turn,
// restores the latest state and returns at once; the missed nights and
// then the game run in the background, shown on the turn's screen. The
// ctx covers only the setup; the turn lasts until Hangup or the game
// ends.
func (s *Service) OpenTurn(ctx context.Context, universeID, userID string) (*Turn, error) {
	s.once.Do(s.defaults)
	u, err := lookup(ctx, s.Pool, universeID, userID)
	if err != nil {
		return nil, err
	}
	v, err := universes.GameVersion(u.version)
	if err != nil {
		return nil, err
	}
	// A call the last server suspended for this player carries on.
	if sess, err := s.openResumed(ctx, u, v, universeID, userID); sess != nil || err != nil {
		return sess, err
	}
	// A call a crashed server left is saved before anyone takes over
	// its lease and plays on from the last save instead (salvage.go).
	s.Salvage(ctx, universeID)
	l, err := take(ctx, s.Pool, universeID, userID, s.LeaseTTL, s.Presence.ID())
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(s.WorkDir, universeID, "turn-"+l.token)
	var day *time.Time
	// Read again under the lease: the owner may have loaded a save
	// (package saves) since lookup.
	u.blobKey, err = s.blobKey(ctx, universeID)
	if err == nil {
		err = s.restore(ctx, u.blobKey, dir)
	}
	if err == nil {
		s.upgradeFixes(ctx, universeID, dir)
		day, err = setCalendar(ctx, s, universeID, dir)
	}
	if err != nil {
		os.RemoveAll(dir)
		if rerr := l.release(context.Background(), s.Pool); rerr != nil {
			return nil, errors.Join(err, rerr)
		}
		return nil, err
	}
	sess := newTurn(s, l, &game.Session{
		Version: v,
		GameDir: dir,
		Caller:  game.Caller{Name: u.handle, Node: 1, Minutes: int(s.MaxTurn / time.Minute)},
	}, s.maxCatchUp(ctx))
	sess.userID = userID
	sess.version = u.version
	sess.day = day
	if u.turns.Rolling() {
		sess.rolling = &rollingGrant{mode: u.turns, now: u.now, at: u.grantedAt}
	}
	// A helper since withdrawn from the catalogue is simply not used.
	if h, ok := helpers.Lookup(helpers.Chosen(u.helper, u.assist)); ok {
		sess.helper = &helperRun{h: h, dir: dir + "-helper", game: u.name}
		sess.keys = &keyFeed{in: sess.in}
		sess.tap.disable() // the helper's PC types for the player
	}
	sess.state.changed() // the call's state, filled in, for a crash to salvage by
	return s.launch(sess, func() {
		sess.state.stop()
		os.RemoveAll(dir)
		l.release(context.Background(), s.Pool)
	})
}

// launch runs sess in the background as a live turn, unless the server
// is shutting down: then refuse undoes the open and Open fails.
func (s *Service) launch(sess *Turn, refuse func()) (*Turn, error) {
	s.mu.Lock()
	if s.closing {
		s.mu.Unlock()
		refuse()
		return nil, ErrShuttingDown
	}
	if s.live == nil {
		s.live = map[*Turn]bool{}
	}
	s.live[sess] = true
	s.wg.Add(1)
	s.mu.Unlock()
	go func() {
		defer s.wg.Done()
		sess.run()
		s.mu.Lock()
		delete(s.live, sess)
		s.mu.Unlock()
	}()
	return sess, nil
}

func (s *Service) restore(ctx context.Context, key, dir string) error {
	r, err := s.Blobs.Get(ctx, key)
	if err != nil {
		return err
	}
	data, err := io.ReadAll(r)
	r.Close()
	if err != nil {
		return err
	}
	return snapshot.Restore(ctx, s.Bases, data, dir)
}

// Shutdown suspends every live turn it can, for the next server to
// pick up (suspend.go), hangs up the rest, and waits (until ctx ends)
// for them to be parked or saved, as when the server stops. Open fails
// with ErrShuttingDown from then on.
func (s *Service) Shutdown(ctx context.Context) error {
	s.mu.Lock()
	s.closing = true
	for sess := range s.live {
		if s.ResumeWindow < 0 || !sess.suspend() {
			sess.Hangup()
		}
	}
	s.mu.Unlock()
	done := make(chan struct{})
	go func() { s.wg.Wait(); close(done) }()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
