// Package users is the global account store: users, their emails, and
// global roles. Users are global (like GitHub accounts), not owned by a
// tenant; see twmp/docs/accounts.md for how orgs would sit beside them.
package users

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// DB is what the store needs from a pool or a transaction, so callers
// (the admin package) can compose user changes with audit rows in one tx.
type DB interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// ErrNotFound means no such user.
var ErrNotFound = errors.New("user not found")

// User is one account.
type User struct {
	ID          string
	Handle      string // "" until chosen
	DisplayName string
	AvatarURL   string
	DisabledAt  *time.Time
	CreatedAt   time.Time
	LastSeenAt  *time.Time
	Email       string // first verified email, for display
}

// Disabled reports whether an admin has switched the account off.
func (u *User) Disabled() bool { return u.DisabledAt != nil }

// Name is what to call the user on screen.
func (u *User) Name() string {
	switch {
	case u.Handle != "":
		return u.Handle
	case u.DisplayName != "":
		return u.DisplayName
	}
	return "New caller"
}

const userCols = `u.id, coalesce(u.handle, ''), u.display_name, u.avatar_url,
	u.disabled_at, u.created_at, u.last_seen_at,
	coalesce((SELECT e.email FROM user_emails e WHERE e.user_id = u.id
		ORDER BY e.verified_at NULLS LAST, e.created_at LIMIT 1), '')`

func scanUser(row pgx.Row) (*User, error) {
	var u User
	err := row.Scan(&u.ID, &u.Handle, &u.DisplayName, &u.AvatarURL,
		&u.DisabledAt, &u.CreatedAt, &u.LastSeenAt, &u.Email)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &u, err
}

// Get loads a user by id.
func Get(ctx context.Context, db DB, id string) (*User, error) {
	return scanUser(db.QueryRow(ctx, `SELECT `+userCols+` FROM users u WHERE u.id = $1`, id))
}

// ByEmail finds the user who owns an address (verified or not).
func ByEmail(ctx context.Context, db DB, email string) (*User, error) {
	return scanUser(db.QueryRow(ctx, `SELECT `+userCols+`
		FROM users u JOIN user_emails ue ON ue.user_id = u.id
		WHERE ue.email = $1`, strings.ToLower(email)))
}

// ByVerifiedEmail is ByEmail limited to proven addresses: identities are
// linked only through these, so a typo'd address can't capture an account.
func ByVerifiedEmail(ctx context.Context, db DB, email string) (*User, error) {
	return scanUser(db.QueryRow(ctx, `SELECT `+userCols+`
		FROM users u JOIN user_emails ue ON ue.user_id = u.id
		WHERE ue.email = $1 AND ue.verified_at IS NOT NULL`, strings.ToLower(email)))
}

// Create makes a user owning a verified email address.
func Create(ctx context.Context, db DB, email, displayName, avatarURL string) (*User, error) {
	var id string
	err := db.QueryRow(ctx, `INSERT INTO users (display_name, avatar_url)
		VALUES ($1, $2) RETURNING id`, displayName, avatarURL).Scan(&id)
	if err != nil {
		return nil, fmt.Errorf("creating user: %w", err)
	}
	if err := AddEmail(ctx, db, id, email, true); err != nil {
		return nil, err
	}
	return Get(ctx, db, id)
}

// AddEmail attaches an address to a user, marking it verified if asked.
// Adding an address the user already has just (re)verifies it.
func AddEmail(ctx context.Context, db DB, userID, email string, verified bool) error {
	_, err := db.Exec(ctx, `INSERT INTO user_emails (email, user_id, verified_at)
		VALUES ($1, $2, CASE WHEN $3 THEN now() END)
		ON CONFLICT (email) DO UPDATE SET verified_at = coalesce(user_emails.verified_at, excluded.verified_at)
		WHERE user_emails.user_id = excluded.user_id`,
		strings.ToLower(email), userID, verified)
	if err != nil {
		return fmt.Errorf("adding email: %w", err)
	}
	return nil
}

// Emails lists a user's addresses.
func Emails(ctx context.Context, db DB, userID string) ([]Email, error) {
	rows, err := db.Query(ctx, `SELECT email, verified_at FROM user_emails
		WHERE user_id = $1 ORDER BY created_at`, userID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Email, error) {
		var e Email
		err := r.Scan(&e.Address, &e.VerifiedAt)
		return e, err
	})
}

// Email is one of a user's addresses.
type Email struct {
	Address    string
	VerifiedAt *time.Time
}

// SetHandle claims a handle for a user, enforcing the rules and
// case-insensitive uniqueness (the unique index is the real guard).
func SetHandle(ctx context.Context, db DB, userID, handle string) (string, error) {
	h, err := NormalizeHandle(handle)
	if err != nil {
		return "", err
	}
	_, err = db.Exec(ctx, `UPDATE users SET handle = $2 WHERE id = $1`, userID, h)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return "", ErrHandleTaken
	}
	if err != nil {
		return "", fmt.Errorf("setting handle: %w", err)
	}
	return h, nil
}

// SetDisplayName changes the free-form name shown beside the handle.
func SetDisplayName(ctx context.Context, db DB, userID, name string) error {
	name = strings.Join(strings.Fields(name), " ")
	if len([]rune(name)) > 60 {
		return errors.New("display names are at most 60 characters")
	}
	_, err := db.Exec(ctx, `UPDATE users SET display_name = $2 WHERE id = $1`, userID, name)
	return err
}

// SetDisabled switches an account off or back on.
func SetDisabled(ctx context.Context, db DB, userID string, disabled bool) error {
	tag, err := db.Exec(ctx, `UPDATE users SET disabled_at = CASE WHEN $2 THEN coalesce(disabled_at, now()) END
		WHERE id = $1`, userID, disabled)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// Touch records that the user was just seen.
func Touch(ctx context.Context, db DB, userID string) error {
	_, err := db.Exec(ctx, `UPDATE users SET last_seen_at = now() WHERE id = $1`, userID)
	return err
}

// Search lists users whose handle, display name or email contains q,
// newest first. An empty q lists everyone.
func Search(ctx context.Context, db DB, q string, limit, offset int) ([]*User, error) {
	pat := "%" + escapeLike(strings.ToLower(strings.TrimSpace(q))) + "%"
	rows, err := db.Query(ctx, `SELECT `+userCols+` FROM users u
		WHERE $1 = '%%' OR lower(coalesce(u.handle, '')) LIKE $1 OR lower(u.display_name) LIKE $1
			OR EXISTS (SELECT 1 FROM user_emails e WHERE e.user_id = u.id AND e.email LIKE $1)
		ORDER BY u.created_at DESC LIMIT $2 OFFSET $3`, pat, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}
