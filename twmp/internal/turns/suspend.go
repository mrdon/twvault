package turns

import (
	"context"
	"errors"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mrdon/twvault/internal/dos"
)

// Seamless restarts (docs/server.md, "Restarts"). A deploy stops the
// server under live calls. Instead of hanging them up, it suspends each
// game where it waits at a prompt (dos.Machine.Suspend: the game sees
// nothing), keeps its working directory, recording and state file, and
// marks the lease suspended for the player's return. The player's page
// reconnects by itself; the new server rebuilds the call by replaying
// the recording (resume.go) and repaints the screen. A player who
// doesn't come back within the window has the call salvaged as it was
// left (salvage.go): the game was at a prompt, so its files are whole.

// DefaultResumeWindow is how long a suspended call waits for its
// player before it is saved as left.
const DefaultResumeWindow = 10 * time.Minute

// suspendWait is how long a suspending game may take to reach a
// prompt before it is stopped where it is; a replay rebuilds any
// point, a prompt only makes the pause tidier.
const suspendWait = 5 * time.Second

// Suspended files: while a call is rebuilt, the game left at the
// suspension and its recording are kept apart from the new ones, so a
// rebuild that fails (or is itself stopped) can go back to them.
const (
	suspendedDir = ".suspended" // after the working directory's name
	prevRecord   = ".prev"      // after the recording's
)

// suspend keeps the lease for its player's return, until window from
// now: no server holds it, so no presence sweep frees it, and only its
// player resumes it (resumeLease) until it expires.
func (l *lease) suspend(ctx context.Context, db *pgxpool.Pool, window time.Duration) error {
	tag, err := db.Exec(ctx, `UPDATE universe_turns SET suspended_at = now(),
			expires_at = now() + make_interval(secs => $3), server_id = NULL
		WHERE universe_id = $1 AND token = $2`, l.universeID, l.token, window.Seconds())
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errLostTurn
	}
	return nil
}

// resumeLease takes userID's suspended lease on universeID for this
// server; nil if there is none. A lease whose window has passed is
// still theirs until a salvage claims it (which clears suspended_at).
func resumeLease(ctx context.Context, db *pgxpool.Pool, universeID, userID string, ttl time.Duration, server int32) (*lease, error) {
	var tok string
	err := db.QueryRow(ctx, `UPDATE universe_turns SET suspended_at = NULL, phase = 'playing',
			expires_at = now() + make_interval(secs => $3), server_id = nullif($4::integer, 0)
		WHERE universe_id::text = $1 AND user_id::text = $2 AND suspended_at IS NOT NULL
		RETURNING token::text`, universeID, userID, ttl.Seconds(), server).Scan(&tok)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &lease{universeID: universeID, token: tok}, nil
}

// HangUpPaused ends userID's call in universeID that a restart
// suspended, without picking it up: the window is closed now, and the
// call is salvaged as a player who never came back would have it. A
// suspended lease otherwise holds the game, shown as theirs, until the
// window runs out. False if they had no suspended call.
func (s *Service) HangUpPaused(ctx context.Context, universeID, userID string) (bool, error) {
	s.once.Do(s.defaults)
	tag, err := s.Pool.Exec(ctx, `UPDATE universe_turns SET expires_at = now() - interval '1 second'
		WHERE universe_id::text = $1 AND user_id::text = $2 AND suspended_at IS NOT NULL AND server_id IS NULL`,
		universeID, userID)
	if err != nil {
		return false, err
	}
	if tag.RowsAffected() == 0 {
		return false, nil
	}
	s.Salvage(ctx, universeID)
	return true, nil
}

// suspend asks the turn's game to stop for a restart, at its next
// prompt; false if the call can't be resumed and should be hung up as
// before: not recorded, played through a period helper's PC (which
// isn't recorded), or not yet in the game (the missed nights).
func (t *Turn) suspend() bool {
	t.mu.Lock()
	m, live, done := t.machine, t.game != nil, t.hungUp || t.ended
	ok := !done && m != nil && t.helper == nil && t.gs.Record != ""
	if ok {
		t.suspending = true
	}
	t.mu.Unlock()
	if !ok {
		return false
	}
	if !live {
		// Still catching up from an earlier restart: what it rebuilt is
		// dropped, and the next server starts from the same suspension.
		m.Stop()
		return true
	}
	m.Suspend()
	time.AfterFunc(suspendWait, m.Stop) // a game that never waits for keys
	return true
}

// Suspended reports whether the call ended because the server is
// restarting, to be picked up again (play.Suspender).
func (t *Turn) Suspended() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.suspended
}

// park ends a suspended call: the files stay for the next server, the
// lease is marked suspended, and the player's page is told to call
// back. If the lease can't be marked, the game (stopped at a prompt) is
// saved as a hang-up would have.
func (t *Turn) park() bool {
	ctx := context.Background()
	t.mu.Lock()
	rebuilding := t.game == nil // stopped while catching up
	t.mu.Unlock()
	if rebuilding {
		// Back to the suspension it was rebuilding.
		normalizeSuspended(t.gs.GameDir)
	}
	// The state file is final before the lease says the call can be
	// resumed: the next server reads it as soon as it can.
	t.state.stopKeeping()
	if err := t.lease.suspend(ctx, t.svc.Pool, t.svc.ResumeWindow); err != nil {
		t.mu.Lock()
		t.suspending = false
		t.mu.Unlock()
		return false
	}
	t.mu.Lock()
	t.suspended = true
	t.mu.Unlock()
	t.out.close()
	return true
}

// normalizeSuspended puts a suspended call's files back as the
// suspension left them, undoing a rebuild that didn't finish: the
// recording and directory kept aside go back in place of new ones.
func normalizeSuspended(dir string) {
	rec := dir + ".twrec"
	if _, err := os.Stat(rec + prevRecord); err == nil {
		_ = os.Rename(rec+prevRecord, rec)
	}
	if _, err := os.Stat(dir + suspendedDir); err == nil {
		_ = os.RemoveAll(dir)
		_ = os.Rename(dir+suspendedDir, dir)
	}
}

// isStop reports a game stopped by Stop or Suspend.
func isStop(err error) bool { return errors.Is(err, dos.ErrStopped) }
