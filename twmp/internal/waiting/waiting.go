// Package waiting is for players who find someone else on a game: who
// is on and since when (the turn lease), and a one-time email once the
// game is free, for those who ask for it (notify.go). Players in a game
// see each other's handles already, so naming who is on shows nothing
// new.
package waiting

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mrdon/twvault/twmp/internal/users"
)

// OnNow is the player on a game's line.
type OnNow struct {
	UserID string
	Handle string
	Since  time.Time
	// Saving: their session has ended; the game is held while their
	// call is saved.
	Saving bool
}

// Current returns who is on the game now, nil if nobody is. A lease
// past its expiry (its holder crashed) counts as free, as turns does.
func Current(ctx context.Context, db users.DB, universeID string) (*OnNow, error) {
	var o OnNow
	err := db.QueryRow(ctx, `SELECT t.user_id::text,
			coalesce(nullif(h.handle, ''), nullif(h.display_name, ''), 'A player'), t.taken_at,
			t.phase = 'saving'
		FROM universe_turns t JOIN users h ON h.id = t.user_id
		WHERE t.universe_id = $1 AND t.expires_at > now()`, universeID).Scan(&o.UserID, &o.Handle, &o.Since, &o.Saving)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &o, nil
}

// Ask has userID emailed once when the game is next free. Asking twice
// is harmless. The caller checks userID is a member and someone else is
// on; the sweep drops the ask of anyone who stops being a member.
func Ask(ctx context.Context, db users.DB, universeID, userID string) error {
	_, err := db.Exec(ctx, `INSERT INTO universe_waiters (universe_id, user_id) VALUES ($1, $2)
		ON CONFLICT DO NOTHING`, universeID, userID)
	return err
}

// Asked reports whether userID is waiting for an email about the game.
func Asked(ctx context.Context, db users.DB, universeID, userID string) (bool, error) {
	var ok bool
	err := db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM universe_waiters
		WHERE universe_id = $1 AND user_id = $2)`, universeID, userID).Scan(&ok)
	return ok, err
}

// Cancel takes userID off the game's list. Cancelling when not on it is
// harmless.
func Cancel(ctx context.Context, db users.DB, universeID, userID string) error {
	_, err := db.Exec(ctx, `DELETE FROM universe_waiters WHERE universe_id = $1 AND user_id = $2`, universeID, userID)
	return err
}
