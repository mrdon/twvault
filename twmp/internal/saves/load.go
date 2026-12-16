package saves

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mrdon/twvault/twmp/internal/audit"
	"github.com/mrdon/twvault/twmp/internal/blob"
	"github.com/mrdon/twvault/twmp/internal/users"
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

// Loading is one load of save Seq by ActorID (the owner: the caller
// checks).
type Loading struct {
	UniverseID string
	Seq        int
	ActorID    string
	// Token is the turn lease the caller holds for the load (package
	// turns, which repacks the save); "" takes the lease for the
	// transaction alone.
	Token string
	// Key is the save's game put back as a new save, its calendar moved
	// back Days days to the save's date; Offset is its game.HostOffset.
	// "" makes the save itself current, its time left as it is.
	Key    string
	Offset int
	Days   int
}

// Load makes save ld.Seq the game's current state. Everything goes back
// to the save for everyone: the game's files, what the database knew
// of the game's timeline (state.go), the players' helper files, the
// Daily Log, standings and bulletins since. With ld.Key, time is
// frozen at the save too: the game resumes on the save's date (Days),
// and the clocks that count real time (a hot seat day's deadline,
// rolling grants, the rivals' last runs, when the day ends) move on by
// the time since the save, so no night passes and nobody is owed turns
// the save didn't owe them. Newer saves are kept, so a load can itself
// be undone by loading one.
//
// It is refused while anyone holds the game (a call, a suspended call,
// the rivals after a call, a fast forward, a crashed call not yet
// salvaged) or the work after a call is running. Holding the lease, a
// player pressing Play waits and then plays from the loaded save
// (turns reads the latest blob under the lease), and salvage never
// saves a crashed call on top of a load.
func (st *Store) Load(ctx context.Context, ld Loading) error {
	tx, err := st.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var current string
	if err := tx.QueryRow(ctx, `SELECT coalesce(latest_blob, initial_blob, '') FROM universes WHERE id = $1 FOR UPDATE`,
		ld.UniverseID).Scan(&current); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	sv, state, err := loadable(ctx, tx, ld.UniverseID, ld.Seq)
	if err != nil {
		return err
	}
	tok := ld.Token
	if tok != "" {
		var one int
		err = tx.QueryRow(ctx, `SELECT 1 FROM universe_turns WHERE universe_id = $1 AND token = $2 FOR UPDATE`,
			ld.UniverseID, tok).Scan(&one)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrBusy // the lease was lost
		}
	} else {
		err = tx.QueryRow(ctx, `INSERT INTO universe_turns (universe_id, user_id, token, expires_at)
			VALUES ($1, $2, gen_random_uuid(), now() + interval '1 minute')
			ON CONFLICT (universe_id) DO NOTHING RETURNING token::text`, ld.UniverseID, ld.ActorID).Scan(&tok)
		if errors.Is(err, pgx.ErrNoRows) {
			return Refusal(ctx, tx, ld.UniverseID)
		}
		if err == nil {
			err = st.exists(ctx, sv.Key)
		}
	}
	if err != nil {
		return err
	}
	// What followed the save in the database (its own referee's
	// bulletins, the Daily Log read after it) is kept up to the next
	// save; everything from then on is undone.
	var cutoff time.Time
	if err := tx.QueryRow(ctx, `SELECT coalesce(min(saved_at), now()) FROM universe_snapshots
		WHERE universe_id = $1 AND saved_at > $2`, ld.UniverseID, sv.SavedAt).Scan(&cutoff); err != nil {
		return err
	}
	for _, q := range []string{
		`DELETE FROM game_news WHERE universe_id = $1 AND seen_at >= $2`,
		`DELETE FROM game_standings WHERE universe_id = $1 AND taken_at >= $2`,
		`DELETE FROM game_bulletins WHERE universe_id = $1 AND created_at >= $2`,
	} {
		if _, err := tx.Exec(ctx, q, ld.UniverseID, cutoff); err != nil {
			return err
		}
	}
	for _, q := range restoreSQL {
		if _, err := tx.Exec(ctx, q, ld.UniverseID, state); err != nil {
			return err
		}
	}
	key := sv.Key
	if ld.Key != "" {
		key = ld.Key
		if err := freezeTime(ctx, tx, ld.UniverseID, *sv.SavedAt, ld.Days, ld.Offset); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE universes SET latest_blob = $2, last_active_at = now() WHERE id = $1`,
		ld.UniverseID, key); err != nil {
		return err
	}
	if ld.Key != "" {
		// The copy is the game's current save, with the state as it now
		// stands (its clocks moved on).
		if err := Record(ctx, tx, Saved{UniverseID: ld.UniverseID, Key: ld.Key, Kind: sv.Kind, UserID: sv.userID,
			Day: sv.Day, From: &ld.Seq}); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE universe_snapshots SET loaded_at = now(), loaded_by = $3
		WHERE universe_id = $1 AND seq = $2`, ld.UniverseID, ld.Seq, ld.ActorID); err != nil {
		return err
	}
	// A finished job's log tells of the undone timeline.
	if _, err := tx.Exec(ctx, `DELETE FROM forward_jobs WHERE universe_id = $1 AND state <> 'running'`, ld.UniverseID); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, &ld.ActorID, audit.GameLoad, nil,
		map[string]any{"id": ld.UniverseID, "seq": ld.Seq, "key": key, "was": current, "days": ld.Days}); err != nil {
		return err
	}
	if ld.Token == "" {
		if _, err := tx.Exec(ctx, `DELETE FROM universe_turns WHERE universe_id = $1 AND token = $2`, ld.UniverseID, tok); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// freezeTime freezes time at the save for the game, saved at savedAt,
// whose calendar was moved back days to its game.HostOffset offset: the
// clocks that count real time move on by the time since.
func freezeTime(ctx context.Context, tx pgx.Tx, universeID string, savedAt time.Time, days, offset int) error {
	if _, err := tx.Exec(ctx, `UPDATE universes SET day_offset = $2,
			last_day_ends = last_day_ends + make_interval(days => $3),
			day_started_at = day_started_at + (now() - $4::timestamptz)
		WHERE id = $1`, universeID, offset, days, savedAt); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE universe_members SET turns_granted_at = turns_granted_at + (now() - $2::timestamptz)
		WHERE universe_id = $1`, universeID, savedAt); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `UPDATE universe_rivals SET last_run_at = last_run_at + (now() - $2::timestamptz)
		WHERE universe_id = $1`, universeID, savedAt)
	return err
}

// saveRow is a save as a load needs it.
type saveRow struct {
	Save
	userID string
}

// loadable checks save seq may be loaded now: it kept its state, it
// isn't the game's current state (or a copy of it a load just made),
// and no call's work is still running.
func loadable(ctx context.Context, db users.DB, universeID string, seq int) (saveRow, []byte, error) {
	var sv saveRow
	var state []byte
	var current bool
	err := db.QueryRow(ctx, `SELECT s.blob_key, s.kind, coalesce(s.user_id::text, ''), s.game_day, s.saved_at, s.state,
			EXISTS (SELECT 1 FROM universe_snapshots c WHERE c.universe_id = s.universe_id
				AND c.blob_key = coalesce(u.latest_blob, u.initial_blob)
				AND (c.seq = s.seq OR c.loaded_from = s.seq))
		FROM universe_snapshots s JOIN universes u ON u.id = s.universe_id
		WHERE s.universe_id = $1 AND s.seq = $2`, universeID, seq).
		Scan(&sv.Key, &sv.Kind, &sv.userID, &sv.Day, &sv.SavedAt, &state, &current)
	sv.Seq = seq
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return sv, nil, ErrNotFound
	case err != nil:
		return sv, nil, err
	case state == nil:
		return sv, nil, ErrNotLoadable
	case current:
		return sv, nil, ErrCurrent
	}
	// A call's work after its lease is let go (the referee, the replay,
	// the Daily Log) runs as its job; a job the server stopped touching
	// a minute ago was cut off by a restart (forwards.stale).
	var working bool
	if err := db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM forward_jobs WHERE universe_id = $1 AND state = 'running'
			AND updated_at > now() - interval '1 minute')`, universeID).Scan(&working); err != nil {
		return sv, nil, err
	}
	if working {
		return sv, nil, ErrBusy
	}
	return sv, state, nil
}

// Check says whether save seq may be loaded now, before the work of
// loading it starts, and returns it.
func Check(ctx context.Context, db users.DB, universeID string, seq int) (Save, error) {
	sv, _, err := loadable(ctx, db, universeID, seq)
	return sv.Save, err
}

// Refusal is why the game's turn lease can't be had: ErrSuspended for
// a call waiting for its player, else ErrBusy.
func Refusal(ctx context.Context, db users.DB, universeID string) error {
	var suspended bool
	if err := db.QueryRow(ctx, `SELECT coalesce(bool_or(suspended_at IS NOT NULL), false) FROM universe_turns
		WHERE universe_id = $1`, universeID).Scan(&suspended); err != nil {
		return err
	}
	if suspended {
		return ErrSuspended
	}
	return ErrBusy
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
