package web

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/coder/websocket"

	"github.com/mrdon/twvault/twmp/internal/play"
)

// A player who reloads the play page, or opens it again, takes over
// their own call: the old one hangs up (the game saves, as when a
// browser leaves) and the new one waits for it rather than being told
// "You're already on this game in another window" until the old socket
// times out. Only a call on this server can be taken over; a turn held
// elsewhere (another server, or a crash) still waits out its lease.

const (
	closeTakenOver = websocket.StatusCode(4012)
	msgTakenOver   = "You opened this game in another window."
	// takeoverWait is how long a new call waits for the old one to save
	// and give up the turn.
	takeoverWait = 90 * time.Second
	// leaseRetry is how often a taking-over call tries for the turn,
	// which the old call's session gives up a moment after it ends.
	leaseRetry = 250 * time.Millisecond
)

// liveCall is a call in progress on this server.
type liveCall struct {
	takeOver func()        // hangs it up for a newer call
	done     chan struct{} // closed once it has ended
	events   *eventLog     // its helper's recent events, for feedback (under calls.mu)
}

// calls are the live calls by universe and user.
type calls struct {
	mu sync.Mutex
	m  map[[2]string]*liveCall
	// n counts the calls in progress (takeovers included); idle, made
	// by WaitCalls, is closed when n falls to 0. Not a WaitGroup: calls
	// still arrive while the server shuts down, and a WaitGroup's Add
	// from zero must not race its Wait.
	n    int
	idle chan struct{}
}

// WaitCalls waits (until ctx ends) for the calls in progress to finish
// with their browsers: at shutdown, so a suspended call's page hears
// it should call back (closeResume) before the process goes.
func (s *Server) WaitCalls(ctx context.Context) error {
	c := &s.calls
	c.mu.Lock()
	if c.n == 0 {
		c.mu.Unlock()
		return nil
	}
	if c.idle == nil {
		c.idle = make(chan struct{})
	}
	idle := c.idle
	c.mu.Unlock()
	select {
	case <-idle:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// live says whether the user has a call on this game on this server.
func (c *calls) live(universe, user string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.m[[2]string{universe, user}] != nil
}

// eventsOf is the helper's event log of the user's live call on this
// game, or nil: feedback sent over HTTP attaches it (feedback.go).
func (c *calls) eventsOf(universe, user string) *eventLog {
	c.mu.Lock()
	defer c.mu.Unlock()
	if lc := c.m[[2]string{universe, user}]; lc != nil {
		return lc.events
	}
	return nil
}

// setEvents gives a live call its event log once its helper starts.
func (c *calls) setEvents(lc *liveCall, l *eventLog) {
	c.mu.Lock()
	lc.events = l
	c.mu.Unlock()
}

// add records a call; the returned func removes it when it ends.
func (c *calls) add(universe, user string, takeOver func()) (lc, prev *liveCall, remove func()) {
	k := [2]string{universe, user}
	lc = &liveCall{takeOver: takeOver, done: make(chan struct{})}
	c.mu.Lock()
	if c.m == nil {
		c.m = map[[2]string]*liveCall{}
	}
	prev = c.m[k]
	c.m[k] = lc
	c.n++
	c.mu.Unlock()
	return lc, prev, func() {
		c.mu.Lock()
		if c.m[k] == lc {
			delete(c.m, k)
		}
		if c.n--; c.n == 0 && c.idle != nil {
			close(c.idle)
			c.idle = nil
		}
		c.mu.Unlock()
		close(lc.done)
	}
}

// openTakingOver opens the user's session, hanging up their earlier call
// on this server first and waiting for it to give the turn up.
func (s *Server) openTakingOver(ctx context.Context, prev *liveCall, universe, user string) (play.Session, error) {
	if prev == nil {
		return s.play.Open(ctx, universe, user)
	}
	prev.takeOver()
	// The turn comes free once the old game has saved, which may be
	// before its call has finished (its helper saves the notebook last).
	deadline := time.Now().Add(takeoverWait)
	for {
		sess, err := s.play.Open(ctx, universe, user)
		if !errors.Is(err, play.ErrBusy) || time.Now().After(deadline) {
			return sess, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(leaseRetry):
		}
	}
}
