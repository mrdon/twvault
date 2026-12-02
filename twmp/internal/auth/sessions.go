package auth

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mrdon/twvault/twmp/internal/users"
)

// Session is one signed-in browser.
type Session struct {
	ID         string
	UserID     string
	CreatedAt  time.Time
	LastSeenAt time.Time
	ExpiresAt  time.Time
	UserAgent  string
	IP         string
}

// touchEvery limits last_seen writes to one per session per few minutes,
// so page views don't each cost a write.
const touchEvery = 5 * time.Minute

var errNoSession = errors.New("no session")

// CreateSession starts a session and returns the raw cookie token.
func (s *Service) CreateSession(ctx context.Context, userID, userAgent, ip string) (string, error) {
	raw, hash := newToken()
	if len(userAgent) > 300 {
		userAgent = userAgent[:300]
	}
	_, err := s.Pool.Exec(ctx, `INSERT INTO sessions (token_hash, user_id, expires_at, user_agent, ip)
		VALUES ($1, $2, $3, $4, $5)`, hash, userID, time.Now().Add(s.SessionTTL), userAgent, ip)
	if err != nil {
		return "", fmt.Errorf("creating session: %w", err)
	}
	if err := users.Touch(ctx, s.Pool, userID); err != nil {
		return "", err
	}
	return raw, nil
}

// lookup resolves a cookie token to its live session and user. Revoked
// and expired sessions, and sessions of disabled users, don't resolve.
func (s *Service) lookup(ctx context.Context, raw string) (*Session, *users.User, error) {
	var sess Session
	err := s.Pool.QueryRow(ctx, `SELECT s.id, s.user_id, s.created_at, s.last_seen_at, s.expires_at, s.user_agent, s.ip
		FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = $1 AND s.revoked_at IS NULL AND s.expires_at > now() AND u.disabled_at IS NULL`,
		hashToken(raw)).Scan(&sess.ID, &sess.UserID, &sess.CreatedAt, &sess.LastSeenAt, &sess.ExpiresAt, &sess.UserAgent, &sess.IP)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, errNoSession
	}
	if err != nil {
		return nil, nil, err
	}
	if time.Since(sess.LastSeenAt) > touchEvery {
		if _, err := s.Pool.Exec(ctx, `UPDATE sessions SET last_seen_at = now() WHERE id = $1`, sess.ID); err != nil {
			return nil, nil, err
		}
		if err := users.Touch(ctx, s.Pool, sess.UserID); err != nil {
			return nil, nil, err
		}
	}
	u, err := users.Get(ctx, s.Pool, sess.UserID)
	return &sess, u, err
}

// Sessions lists a user's live sessions, most recently used first.
func (s *Service) Sessions(ctx context.Context, userID string) ([]Session, error) {
	return ListSessions(ctx, s.Pool, userID)
}

// ListSessions lists a user's live sessions, most recently used first.
func ListSessions(ctx context.Context, db users.DB, userID string) ([]Session, error) {
	rows, err := db.Query(ctx, `SELECT id, user_id, created_at, last_seen_at, expires_at, user_agent, ip
		FROM sessions WHERE user_id = $1 AND revoked_at IS NULL AND expires_at > now()
		ORDER BY last_seen_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Session])
}

// RevokeSession ends one of a user's sessions. Scoping by user stops one
// caller revoking another's session by guessing ids.
func (s *Service) RevokeSession(ctx context.Context, userID, sessionID string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE sessions SET revoked_at = now()
		WHERE id = $1 AND user_id = $2 AND revoked_at IS NULL`, sessionID, userID)
	return err
}

// RevokeAllSessions ends every session a user has, returning how many.
func RevokeAllSessions(ctx context.Context, db users.DB, userID string) (int64, error) {
	tag, err := db.Exec(ctx, `UPDATE sessions SET revoked_at = now()
		WHERE user_id = $1 AND revoked_at IS NULL AND expires_at > now()`, userID)
	return tag.RowsAffected(), err
}
