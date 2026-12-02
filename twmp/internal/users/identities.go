package users

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// Identity is a linked social login.
type Identity struct {
	ID         string
	UserID     string
	Provider   string
	Subject    string
	Email      string
	CreatedAt  time.Time
	LastUsedAt time.Time
}

// IdentityOwner returns the user id linked to a provider account, or
// ErrNotFound.
func IdentityOwner(ctx context.Context, db DB, provider, subject string) (string, error) {
	var id string
	err := db.QueryRow(ctx, `UPDATE identities SET last_used_at = now()
		WHERE provider = $1 AND subject = $2 RETURNING user_id`, provider, subject).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	return id, err
}

// LinkIdentity attaches a provider account to a user.
func LinkIdentity(ctx context.Context, db DB, userID, provider, subject, email string) error {
	_, err := db.Exec(ctx, `INSERT INTO identities (user_id, provider, subject, email)
		VALUES ($1, $2, $3, $4)`, userID, provider, subject, email)
	if err != nil {
		return fmt.Errorf("linking %s identity: %w", provider, err)
	}
	return nil
}

// Identities lists a user's linked logins.
func Identities(ctx context.Context, db DB, userID string) ([]Identity, error) {
	rows, err := db.Query(ctx, `SELECT id, user_id, provider, subject, email, created_at, last_used_at
		FROM identities WHERE user_id = $1 ORDER BY created_at`, userID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Identity])
}

// Unlink removes one of the user's identities.
func Unlink(ctx context.Context, db DB, userID, identityID string) error {
	_, err := db.Exec(ctx, `DELETE FROM identities WHERE id = $1 AND user_id = $2`, identityID, userID)
	return err
}
