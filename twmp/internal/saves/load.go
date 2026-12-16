package saves

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mrdon/twvault/twmp/internal/audit"
	"github.com/mrdon/twvault/twmp/internal/blob"
)

var (
	// ErrBusy: someone is on the game, or the work after a call or a
	// fast forward is still running.
	ErrBusy = errors.New("someone is playing this game right now, or it's still saving; try again when it's free")
	// ErrSuspended: a call the server suspended for a restart is waiting
	// for its player; it must be finished first.
	ErrSuspended = errors.New("a call is waiting for its player after a server restart; load once it has ended")
	// ErrNotLoadable: a save made before saves kept the game's state.
	ErrNotLoadable = errors.New("this save was made before saves could be loaded")
	// ErrCurrent: the save is already the game's current state.
	ErrCurrent = errors.New("the game is already at this save")
)

// Store loads saves; it needs the blobs to check the save is there.
type Store struct {
	Pool  *pgxpool.Pool
	Blobs blob.Store
}

// Load makes save seq the game's current state, by actorID (the owner:
// the caller checks). Everything saved after it is undone for everyone:
// the game's files go back to the save, and so does what the database
// knew of the game's timeline (state.go), the Daily Log, the standings
// and the bulletins since. Newer saves are kept and can be loaded in
// turn. It is refused while anyone holds the game (a call, a suspended
// call, the rivals after a call, a fast forward, a crashed call not yet
// salvaged) or the work after a call is running.
//
// Races: the load holds the game's turn lease for its transaction (an
// uncommitted universe_turns row), so a player pressing Play waits on
// it and then plays from the loaded save (turns reads the latest blob
// under the lease); and it can't take a lease anyone else has, live or
// abandoned, so salvage never saves a crashed call on top of a load.
func (st *Store) Load(ctx context.Context, universeID string, seq int, actorID string) error {
	tx, err := st.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var current string
	if err := tx.QueryRow(ctx, `SELECT coalesce(latest_blob, initial_blob, '') FROM universes WHERE id = $1 FOR UPDATE`,
		universeID).Scan(&current); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	var key string
	var state []byte
	var savedAt time.Time
	err = tx.QueryRow(ctx, `SELECT blob_key, state, saved_at FROM universe_snapshots WHERE universe_id = $1 AND seq = $2`,
		universeID, seq).Scan(&key, &state, &savedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	switch {
	case state == nil:
		return ErrNotLoadable
	case key == current:
		return ErrCurrent
	}
	// A call's work after its lease is let go (the referee, the replay,
	// the Daily Log) runs as its job; a job the server stopped touching
	// a minute ago was cut off by a restart (forwards.stale).
	var working bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM forward_jobs WHERE universe_id = $1 AND state = 'running'
			AND updated_at > now() - interval '1 minute')`, universeID).Scan(&working); err != nil {
		return err
	}
	if working {
		return ErrBusy
	}
	var tok string
	err = tx.QueryRow(ctx, `INSERT INTO universe_turns (universe_id, user_id, token, expires_at)
		VALUES ($1, $2, gen_random_uuid(), now() + interval '1 minute')
		ON CONFLICT (universe_id) DO NOTHING RETURNING token::text`, universeID, actorID).Scan(&tok)
	if errors.Is(err, pgx.ErrNoRows) {
		var suspended bool
		if err := tx.QueryRow(ctx, `SELECT coalesce(bool_or(suspended_at IS NOT NULL), false) FROM universe_turns
			WHERE universe_id = $1`, universeID).Scan(&suspended); err != nil {
			return err
		}
		if suspended {
			return ErrSuspended
		}
		return ErrBusy
	}
	if err != nil {
		return err
	}
	if err := st.exists(ctx, key); err != nil {
		return err
	}
	// What followed the save in the database (its own referee's
	// bulletins, the Daily Log read after it) is kept up to the next
	// save; everything from then on is undone.
	var cutoff time.Time
	if err := tx.QueryRow(ctx, `SELECT coalesce(min(saved_at), now()) FROM universe_snapshots
		WHERE universe_id = $1 AND saved_at > $2`, universeID, savedAt).Scan(&cutoff); err != nil {
		return err
	}
	for _, q := range []string{
		`DELETE FROM game_news WHERE universe_id = $1 AND seen_at >= $2`,
		`DELETE FROM game_standings WHERE universe_id = $1 AND taken_at >= $2`,
		`DELETE FROM game_bulletins WHERE universe_id = $1 AND created_at >= $2`,
	} {
		if _, err := tx.Exec(ctx, q, universeID, cutoff); err != nil {
			return err
		}
	}
	for _, q := range restoreSQL {
		if _, err := tx.Exec(ctx, q, universeID, state); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE universes SET latest_blob = $2, last_active_at = now() WHERE id = $1`,
		universeID, key); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE universe_snapshots SET loaded_at = now(), loaded_by = $3
		WHERE universe_id = $1 AND seq = $2`, universeID, seq, actorID); err != nil {
		return err
	}
	// A finished job's log tells of the undone timeline.
	if _, err := tx.Exec(ctx, `DELETE FROM forward_jobs WHERE universe_id = $1 AND state <> 'running'`, universeID); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, &actorID, audit.GameLoad, nil,
		map[string]any{"id": universeID, "seq": seq, "key": key, "was": current}); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM universe_turns WHERE universe_id = $1 AND token = $2`, universeID, tok); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (st *Store) exists(ctx context.Context, key string) error {
	if st.Blobs == nil {
		return nil
	}
	r, err := st.Blobs.Get(ctx, key)
	if err != nil {
		return err
	}
	return r.Close()
}
