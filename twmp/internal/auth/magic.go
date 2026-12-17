package auth

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mrdon/twvault/twmp/internal/users"
)

// IssueMagicLink creates a one-time sign-in token for an address and
// returns the raw token to put in the emailed link. Requests are
// rate-limited per address (so nobody can flood an inbox) and per IP
// (so nobody can enumerate or spam many inboxes); login_tokens rows are
// the ledger, so limits survive restarts and hold across instances.
func (s *Service) IssueMagicLink(ctx context.Context, email, ip, next string) (string, error) {
	e, ok := users.NormalizeEmail(email)
	if !ok {
		return "", fmt.Errorf("%q doesn't look like an email address", email)
	}
	since := time.Now().Add(-s.LimitWindow)
	var perEmail, perIP int
	err := s.Pool.QueryRow(ctx, `SELECT
			count(*) FILTER (WHERE email = $1),
			count(*) FILTER (WHERE ip = $2 AND $2 <> '')
		FROM login_tokens WHERE created_at > $3 AND (email = $1 OR ip = $2)`,
		e, ip, since).Scan(&perEmail, &perIP)
	if err != nil {
		return "", fmt.Errorf("checking rate limit: %w", err)
	}
	if perEmail >= s.LimitPerEmail || perIP >= s.LimitPerIP {
		return "", ErrRateLimited
	}
	raw, hash := newToken()
	_, err = s.Pool.Exec(ctx, `INSERT INTO login_tokens (token_hash, email, ip, next_path, expires_at)
		VALUES ($1, $2, $3, $4, $5)`, hash, e, ip, SafeNext(next), time.Now().Add(s.MagicTTL))
	if err != nil {
		return "", fmt.Errorf("saving sign-in link: %w", err)
	}
	return raw, nil
}

// PeekMagicLink reports the address a still-valid token is for, without
// using it up. The link's GET only shows a "Sign in" button: mail
// scanners prefetch links, and must not burn the token.
func (s *Service) PeekMagicLink(ctx context.Context, raw string) (string, error) {
	var email string
	err := s.Pool.QueryRow(ctx, `SELECT email FROM login_tokens
		WHERE token_hash = $1 AND used_at IS NULL AND expires_at > now()`, hashToken(raw)).Scan(&email)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrLinkInvalid
	}
	return email, err
}

// ConsumeMagicLink uses up a token, returning the signed-in user and
// where to send them. The UPDATE ... WHERE used_at IS NULL is atomic, so
// two clicks racing can't both succeed.
func (s *Service) ConsumeMagicLink(ctx context.Context, raw string) (*users.User, string, error) {
	var email, next string
	err := s.Pool.QueryRow(ctx, `UPDATE login_tokens SET used_at = now()
		WHERE token_hash = $1 AND used_at IS NULL AND expires_at > now()
		RETURNING email, next_path`, hashToken(raw)).Scan(&email, &next)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, "", ErrLinkInvalid
	}
	if err != nil {
		return nil, "", fmt.Errorf("using sign-in link: %w", err)
	}
	u, err := s.userForEmail(ctx, email)
	return u, next, err
}

// SafeNext keeps post-login redirects on this site: only absolute paths,
// never "//host" or "/\host", which browsers treat as another origin.
func SafeNext(next string) string {
	if len(next) == 0 || next[0] != '/' || len(next) > 512 {
		return ""
	}
	if len(next) > 1 && (next[1] == '/' || next[1] == '\\') {
		return ""
	}
	// Browsers drop tabs and newlines from URLs ("/\t/host" is
	// "//host"), so refuse any control character and any backslash.
	for _, c := range next {
		if c < 0x20 || c == 0x7f || c == '\\' {
			return ""
		}
	}
	return next
}
