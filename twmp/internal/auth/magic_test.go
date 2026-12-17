package auth_test

import (
	"context"
	"errors"
	"testing"

	"github.com/mrdon/twvault/twmp/internal/auth"
	"github.com/mrdon/twvault/twmp/internal/db/testdb"
	"github.com/mrdon/twvault/twmp/internal/users"
)

func newService(t *testing.T) *auth.Service {
	t.Helper()
	return auth.New(testdb.Open(t))
}

func testEmail() string { return "caller-" + testdb.Unique() + "@example.com" }

// testIP keeps per-IP limits from tripping across tests sharing a database.
func testIP() string { return "10.9." + testdb.Unique() }

func TestMagicLinkSignsInOnce(t *testing.T) {
	s := newService(t)
	ctx := context.Background()
	email := testEmail()
	tok, err := s.IssueMagicLink(ctx, email, testIP(), "/account")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := s.PeekMagicLink(ctx, tok); err != nil || got != email {
		t.Fatalf("Peek = %q, %v", got, err)
	}
	u, next, err := s.ConsumeMagicLink(ctx, tok)
	if err != nil {
		t.Fatal(err)
	}
	if next != "/account" || u.Email != email || u.Handle != "" {
		t.Fatalf("got user %+v next %q", u, next)
	}
	if _, _, err := s.ConsumeMagicLink(ctx, tok); !errors.Is(err, auth.ErrLinkInvalid) {
		t.Fatalf("reused link: %v", err)
	}
	if _, err := s.PeekMagicLink(ctx, tok); !errors.Is(err, auth.ErrLinkInvalid) {
		t.Fatalf("peek after use: %v", err)
	}
	// A second link for the same address signs in as the same user.
	tok2, _ := s.IssueMagicLink(ctx, email, testIP(), "")
	u2, _, err := s.ConsumeMagicLink(ctx, tok2)
	if err != nil || u2.ID != u.ID {
		t.Fatalf("second sign-in = %+v, %v; want user %s", u2, err, u.ID)
	}
}

func TestMagicLinkExpires(t *testing.T) {
	s := newService(t)
	ctx := context.Background()
	email := testEmail()
	tok, err := s.IssueMagicLink(ctx, email, testIP(), "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Pool.Exec(ctx, `UPDATE login_tokens SET expires_at = now() - interval '1 second' WHERE email = $1`, email); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.ConsumeMagicLink(ctx, tok); !errors.Is(err, auth.ErrLinkInvalid) {
		t.Fatalf("expired link: %v", err)
	}
	if _, _, err := s.ConsumeMagicLink(ctx, "not-a-token"); !errors.Is(err, auth.ErrLinkInvalid) {
		t.Fatalf("bogus link: %v", err)
	}
}

func TestMagicLinkRateLimits(t *testing.T) {
	s := newService(t)
	ctx := context.Background()
	email, ip := testEmail(), testIP()
	for i := 0; i < s.LimitPerEmail; i++ {
		if _, err := s.IssueMagicLink(ctx, email, testIP(), ""); err != nil {
			t.Fatalf("link %d: %v", i, err)
		}
	}
	if _, err := s.IssueMagicLink(ctx, email, testIP(), ""); !errors.Is(err, auth.ErrRateLimited) {
		t.Fatalf("per-email limit: %v", err)
	}
	s.LimitPerIP = 2
	for i := 0; i < 2; i++ {
		if _, err := s.IssueMagicLink(ctx, testEmail(), ip, ""); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.IssueMagicLink(ctx, testEmail(), ip, ""); !errors.Is(err, auth.ErrRateLimited) {
		t.Fatalf("per-IP limit: %v", err)
	}
}

func TestDisabledUserCannotSignIn(t *testing.T) {
	s := newService(t)
	ctx := context.Background()
	email := testEmail()
	u, err := users.Create(ctx, s.Pool, email, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := users.SetDisabled(ctx, s.Pool, u.ID, true); err != nil {
		t.Fatal(err)
	}
	tok, _ := s.IssueMagicLink(ctx, email, testIP(), "")
	if _, _, err := s.ConsumeMagicLink(ctx, tok); !errors.Is(err, auth.ErrDisabled) {
		t.Fatalf("disabled user signed in: %v", err)
	}
}

func TestAdminBootstrapFromEmail(t *testing.T) {
	s := newService(t)
	ctx := context.Background()
	email := testEmail()
	s.IsAdminEmail = func(e string) bool { return e == email }
	tok, _ := s.IssueMagicLink(ctx, email, testIP(), "")
	u, _, err := s.ConsumeMagicLink(ctx, tok)
	if err != nil {
		t.Fatal(err)
	}
	roles, _ := users.Roles(ctx, s.Pool, u.ID)
	if len(roles) != 1 || roles[0] != users.RoleAdmin {
		t.Fatalf("roles = %v", roles)
	}
	var n int
	_ = s.Pool.QueryRow(ctx, `SELECT count(*) FROM audit_log WHERE target_user_id = $1 AND actor_id IS NULL AND action = 'role.grant'`, u.ID).Scan(&n)
	if n != 1 {
		t.Fatalf("bootstrap audit rows = %d", n)
	}
}

func TestSafeNext(t *testing.T) {
	for in, want := range map[string]string{
		"/account": "/account", "": "", "https://evil.example": "", "//evil.example": "",
		`/\evil.example`: "", "account": "", "/admin/users?q=x": "/admin/users?q=x",
		"/\t/evil.example": "", "/\n/evil.example": "", "/games/x\\..\\evil": "",
		"/games/abc/join": "/games/abc/join",
	} {
		if got := auth.SafeNext(in); got != want {
			t.Errorf("SafeNext(%q) = %q, want %q", in, got, want)
		}
	}
}
