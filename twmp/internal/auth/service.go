package auth

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/twmp/internal/audit"
	"github.com/mrdon/twvault/twmp/internal/users"
)

// Errors shown to callers as friendly messages by the web layer.
var (
	ErrDisabled        = errors.New("this account has been disabled")
	ErrRateLimited     = errors.New("too many sign-in links requested; wait a few minutes and try again")
	ErrLinkInvalid     = errors.New("that sign-in link has expired or was already used")
	ErrNoVerifiedEmail = errors.New("that account didn't give us a verified email address")
	ErrIdentityTaken   = errors.New("that login is already linked to a different account")
)

// Service is the sign-in and session logic. The zero values of the
// limits are replaced by defaults in New.
type Service struct {
	Pool         *pgxpool.Pool
	MagicTTL     time.Duration
	SessionTTL   time.Duration
	SecureCookie bool
	// IsAdminEmail grants admin on sign-in to bootstrap the first admins.
	IsAdminEmail func(string) bool

	// Magic link rate limits, counted over LimitWindow.
	LimitWindow   time.Duration
	LimitPerEmail int
	LimitPerIP    int
}

// New returns a Service with default limits.
func New(pool *pgxpool.Pool) *Service {
	return &Service{
		Pool:          pool,
		MagicTTL:      15 * time.Minute,
		SessionTTL:    30 * 24 * time.Hour,
		IsAdminEmail:  func(string) bool { return false },
		LimitWindow:   15 * time.Minute,
		LimitPerEmail: 3,
		LimitPerIP:    20,
	}
}

// inTx runs fn in a transaction.
func (s *Service) inTx(ctx context.Context, fn func(tx pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, s.Pool, fn)
}

// userForEmail returns the user owning a just-proven email address,
// creating one if it's new. Proving an address (by clicking its link)
// marks it verified.
func (s *Service) userForEmail(ctx context.Context, email string) (*users.User, error) {
	var u *users.User
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		var err error
		u, err = users.ByEmail(ctx, tx, email)
		switch {
		case errors.Is(err, users.ErrNotFound):
			u, err = users.Create(ctx, tx, email, "", "")
		case err == nil:
			err = users.AddEmail(ctx, tx, u.ID, email, true)
		}
		if err != nil {
			return err
		}
		return s.bootstrapAdmin(ctx, tx, u.ID, email)
	})
	if err != nil {
		return nil, err
	}
	if u.Disabled() {
		return nil, ErrDisabled
	}
	return u, nil
}

// bootstrapAdmin grants admin to addresses listed in TWMP_ADMIN_EMAILS,
// so a fresh deploy has someone who can reach /admin. Only called with
// verified addresses.
func (s *Service) bootstrapAdmin(ctx context.Context, tx pgx.Tx, userID, email string) error {
	if !s.IsAdminEmail(email) {
		return nil
	}
	changed, err := users.GrantRole(ctx, tx, userID, users.RoleAdmin, nil)
	if err != nil || !changed {
		return err
	}
	log.Info("twmp: bootstrap admin granted", "user", userID)
	return audit.Record(ctx, tx, nil, audit.RoleGrant, &userID,
		map[string]any{"role": users.RoleAdmin, "via": "TWMP_ADMIN_EMAILS"})
}

// DevLogin signs in as an email address with no proof. The web layer only
// routes to it when TWMP_DEV is on, which config refuses off localhost.
func (s *Service) DevLogin(ctx context.Context, email string) (*users.User, error) {
	e, ok := users.NormalizeEmail(email)
	if !ok {
		return nil, fmt.Errorf("%q is not an email address", email)
	}
	return s.userForEmail(ctx, e)
}
