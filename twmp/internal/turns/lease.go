package turns

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mrdon/twvault/twmp/internal/saves"
	"github.com/mrdon/twvault/twmp/internal/universes"
	"github.com/mrdon/twvault/twmp/internal/victory"
)

// The turn lease is a row in universe_turns. Taking it is one statement,
// so two players pressing Play together can't both win; a row whose
// expiry has passed (its holder crashed, or the server restarted) is
// simply taken over. Every later write by a holder names its token, so
// a holder that lost the lease can't overwrite its successor's work.

// lease is one hold on a universe's turn.
type lease struct {
	universeID string
	token      string
}

func newToken() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	// A UUID's shape, for the uuid column.
	h := hex.EncodeToString(b)
	return h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}

// take claims the turn for userID, for ttl. ErrBusy if someone holds an
// unexpired lease, including userID itself in another session. server
// is the taking server's Presence ID, 0 for none.
func take(ctx context.Context, db *pgxpool.Pool, universeID, userID string, ttl time.Duration, server int32) (*lease, error) {
	tok := newToken()
	err := db.QueryRow(ctx, `INSERT INTO universe_turns (universe_id, user_id, token, expires_at, server_id)
		VALUES ($1, $2, $3, now() + make_interval(secs => $4), nullif($5::integer, 0))
		ON CONFLICT (universe_id) DO UPDATE
			SET user_id = EXCLUDED.user_id, token = EXCLUDED.token,
			    taken_at = now(), expires_at = EXCLUDED.expires_at, server_id = EXCLUDED.server_id,
			    phase = 'playing'
			WHERE universe_turns.expires_at <= now()
		RETURNING token::text`, universeID, userID, tok, ttl.Seconds(), server).Scan(&tok)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrBusy
	}
	if err != nil {
		return nil, err
	}
	return &lease{universeID: universeID, token: tok}, nil
}

// refresh extends the lease, and touches the universe so the retention
// sweep never deletes a game being played. It returns errLostTurn if
// the lease is gone (taken over after it expired, or the game deleted).
func (l *lease) refresh(ctx context.Context, db *pgxpool.Pool, ttl time.Duration) error {
	// A suspended lease keeps its resume window: a refresh racing the
	// turn's park (suspend.go) must not cut it short.
	tag, err := db.Exec(ctx, `UPDATE universe_turns SET expires_at = CASE WHEN suspended_at IS NULL
			THEN now() + make_interval(secs => $3) ELSE expires_at END
		WHERE universe_id = $1 AND token = $2`, l.universeID, l.token, ttl.Seconds())
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errLostTurn
	}
	_, err = db.Exec(ctx, `UPDATE universes SET last_active_at = now() WHERE id = $1`, l.universeID)
	return err
}

// saving marks the lease as held only for the work after its call:
// the player's session has ended (migration 00049). A lease already
// lost is left alone.
func (l *lease) saving(ctx context.Context, db *pgxpool.Pool) error {
	_, err := db.Exec(ctx, `UPDATE universe_turns SET phase = 'saving' WHERE universe_id = $1 AND token = $2`,
		l.universeID, l.token)
	return err
}

// release gives the turn up. Releasing a lease already lost is a no-op.
func (l *lease) release(ctx context.Context, db *pgxpool.Pool) error {
	_, err := db.Exec(ctx, `DELETE FROM universe_turns WHERE universe_id = $1 AND token = $2`,
		l.universeID, l.token)
	return err
}

// nextSnapshotKey hands out a new snapshot blob key. Numbers are never
// reused, even if the blob is never written, so a key is never written
// twice.
func (l *lease) nextSnapshotKey(ctx context.Context, db *pgxpool.Pool) (string, error) {
	var seq int
	err := db.QueryRow(ctx, `UPDATE universes SET snapshot_seq = snapshot_seq + 1
		WHERE id = $1 AND EXISTS (SELECT 1 FROM universe_turns WHERE universe_id = $1 AND token = $2)
		RETURNING snapshot_seq`, l.universeID, l.token).Scan(&seq)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", errLostTurn
	}
	if err != nil {
		return "", err
	}
	return SnapshotKey(l.universeID, seq), nil
}

// SnapshotKey is the blob key of a universe's seq'th saved state.
func SnapshotKey(universeID string, seq int) string {
	return fmt.Sprintf("universes/%s/snap-%06d.zip", universeID, seq)
}

// finish records key as the universe's latest state and releases the
// turn, together, only if this lease still holds it. turnsLeft, if
// known, is the player's turns left as the call ended; doneDay, if set,
// is the game day they finished (universes.MarkDone); grantedAt, if
// set, is their new rolling-turns grant time (rolling.go), saved with
// the turns it granted. keep holds on to the turn instead, for the
// rivals to play after (rivals.go); release gives it up later. c is
// what the call's log row records beyond who and when, and day what the
// game's calendar and the player's day came to. rivals, if set,
// records the rivals' slice before the call, whose moves the snapshot
// holds (rivals.go).
func (l *lease) finish(ctx context.Context, db *pgxpool.Pool, key string, turnsLeft *int, doneDay, grantedAt *time.Time,
	keep bool, c callLog, day dayRecord, rivals RivalSave) error {
	tx, err := db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var userID string
	var started time.Time
	q := `DELETE FROM universe_turns WHERE universe_id = $1 AND token = $2 RETURNING user_id, taken_at`
	if keep {
		q = `SELECT user_id, taken_at FROM universe_turns WHERE universe_id = $1 AND token = $2 FOR UPDATE`
	}
	err = tx.QueryRow(ctx, q, l.universeID, l.token).Scan(&userID, &started)
	if errors.Is(err, pgx.ErrNoRows) {
		return errLostTurn
	}
	if err != nil {
		return err
	}
	// A call on a new game date counts a day played (victory.DaysUp).
	if _, err := tx.Exec(ctx, `UPDATE universes SET latest_blob = $2, last_active_at = now(), day_offset = $3,
			days_played = days_played + CASE WHEN $4::date > coalesce(last_day, '-infinity') THEN 1 ELSE 0 END,
			last_day_ends = CASE WHEN $4::date >= coalesce(last_day, '-infinity') THEN $5 ELSE last_day_ends END,
			last_day = greatest(last_day, $4::date)
		WHERE id = $1`, l.universeID, key, day.offset, day.played, day.ends()); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE universe_members SET last_played_at = now(),
			turns_left = coalesce($3, turns_left), turns_granted_at = coalesce($4, turns_granted_at),
			out_day = coalesce($5::date, out_day)
		WHERE universe_id = $1 AND user_id = $2`,
		l.universeID, userID, turnsLeft, grantedAt, day.played); err != nil {
		return err
	}
	helper := c.helper
	if helper == "" {
		helper = "none"
	}
	if _, err := tx.Exec(ctx, `INSERT INTO universe_turn_log (universe_id, user_id, started_at, turns_used, helper)
		VALUES ($1, $2, $3, $4, $5)`, l.universeID, userID, started, c.turnsUsed, helper); err != nil {
		return err
	}
	if doneDay != nil {
		if _, err := universes.MarkDone(ctx, tx, l.universeID, userID, *doneDay); err != nil {
			return err
		}
	}
	if rivals != nil {
		if err := rivals(ctx, tx); err != nil {
			return err
		}
	}
	kind := saves.Call
	if c.salvaged {
		kind = saves.Salvage
	}
	if err := saves.Record(ctx, tx, saves.Saved{UniverseID: l.universeID, Key: key, Kind: kind, UserID: userID,
		Day: day.played}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// callLog is what a call's universe_turn_log row records beyond who
// and when (migration 00024).
type callLog struct {
	turnsUsed *int   // nil when the game didn't show turns at both ends
	helper    string // "" for none, "kelvin", or a period helper's key
	salvaged  bool   // saved by salvage.go, not the call's own end
}

// universe is what Open needs to know about a universe and the player.
type universe struct {
	version string
	name    string
	blobKey string // the latest state
	handle  string // the member's trader name (universe_members), as the caller name
	helper  string // the player's stored choice, if helpers are allowed (helpers.Chosen)
	assist  bool   // the game allows Kelvin Helper, which a player who hasn't chosen gets
	// turns is how the game hands out turns; grantedAt the member's last
	// rolling grant, and now the database's clock, which grants count by.
	turns     universes.TurnMode
	grantedAt *time.Time
	now       time.Time
}

// lookup checks userID may play universeID and returns what Open needs.
func lookup(ctx context.Context, db *pgxpool.Pool, universeID, userID string) (*universe, error) {
	var u universe
	var status string
	var member, over, awaiting bool
	var key *string
	err := db.QueryRow(ctx, `SELECT u.version, u.name, u.status, coalesce(u.latest_blob, u.initial_blob),
			EXISTS (SELECT 1 FROM universe_members m WHERE m.universe_id = u.id AND m.user_id = $2),
			coalesce((SELECT m.trader_name FROM universe_members m WHERE m.universe_id = u.id AND m.user_id = $2), ''),
			CASE WHEN u.allow_helpers THEN coalesce((SELECT m.helper FROM universe_members m
				WHERE m.universe_id = u.id AND m.user_id = $2), '') ELSE 'none' END, u.allow_assist,
			`+victory.OverSQL("u", "now()")+`, `+victory.AwaitingSQL("u")+`,
			u.turn_mode, u.bank_days, u.grant_hours,
			(SELECT m.turns_granted_at FROM universe_members m WHERE m.universe_id = u.id AND m.user_id = $2), now()
		FROM universes u WHERE u.id::text = $1`, universeID, userID).
		Scan(&u.version, &u.name, &status, &key, &member, &u.handle, &u.helper, &u.assist, &over, &awaiting,
			&u.turns.Mode, &u.turns.BankDays, &u.turns.GrantHours, &u.grantedAt, &u.now)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if !member {
		return nil, ErrNotMember
	}
	if awaiting {
		return nil, ErrAwaitingChoice
	}
	if over {
		return nil, ErrGameOver
	}
	if status != "ready" || key == nil {
		return nil, ErrNotReady
	}
	u.blobKey = *key
	return &u, nil
}
