package admin_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mrdon/twvault/twmp/internal/admin"
	"github.com/mrdon/twvault/twmp/internal/audit"
	"github.com/mrdon/twvault/twmp/internal/auth"
	"github.com/mrdon/twvault/twmp/internal/db/testdb"
	"github.com/mrdon/twvault/twmp/internal/users"
)

func mkUser(t *testing.T, pool *pgxpool.Pool) *users.User {
	t.Helper()
	u, err := users.Create(context.Background(), pool, "u-"+testdb.Unique()+"@example.com", "", "")
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func actions(t *testing.T, pool *pgxpool.Pool, target string) []string {
	t.Helper()
	es, err := audit.List(context.Background(), pool, target, 50)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for i := len(es) - 1; i >= 0; i-- { // oldest first
		out = append(out, es[i].Action+":"+es[i].ActorName)
	}
	return out
}

func TestGrantRevokeAudited(t *testing.T) {
	pool := testdb.Fresh(t)
	ctx := context.Background()
	a := &admin.Admin{Pool: pool}
	boss, target := mkUser(t, pool), mkUser(t, pool)
	if _, err := users.SetHandle(ctx, pool, boss.ID, "Boss"); err != nil {
		t.Fatal(err)
	}
	if err := a.GrantRole(ctx, nil, boss.ID, users.RoleAdmin); err != nil {
		t.Fatal(err)
	}
	if err := a.GrantRole(ctx, &boss.ID, target.ID, users.RoleAdmin); err != nil {
		t.Fatal(err)
	}
	// Granting again changes nothing and isn't logged twice.
	if err := a.GrantRole(ctx, &boss.ID, target.ID, users.RoleAdmin); err != nil {
		t.Fatal(err)
	}
	if err := a.RevokeRole(ctx, &boss.ID, target.ID, users.RoleAdmin); err != nil {
		t.Fatal(err)
	}
	if err := a.GrantRole(ctx, &boss.ID, target.ID, "wizard"); !errors.Is(err, users.ErrUnknownRole) {
		t.Fatalf("unknown role: %v", err)
	}
	got := actions(t, pool, target.ID)
	want := []string{"role.grant:Boss", "role.revoke:Boss"}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("audit = %v, want %v", got, want)
	}
	if got := actions(t, pool, boss.ID); len(got) != 1 || got[0] != "role.grant:" {
		t.Fatalf("system grant audit = %v", got)
	}
}

func TestCannotRemoveLastAdmin(t *testing.T) {
	pool := testdb.Fresh(t)
	ctx := context.Background()
	a := &admin.Admin{Pool: pool}
	only := mkUser(t, pool)
	if err := a.GrantRole(ctx, nil, only.ID, users.RoleAdmin); err != nil {
		t.Fatal(err)
	}
	if err := a.RevokeRole(ctx, &only.ID, only.ID, users.RoleAdmin); !errors.Is(err, admin.ErrLastAdmin) {
		t.Fatalf("revoked the last admin: %v", err)
	}
	if err := a.SetDisabled(ctx, &only.ID, only.ID, true); !errors.Is(err, admin.ErrLastAdmin) {
		t.Fatalf("disabled the last admin: %v", err)
	}
	second := mkUser(t, pool)
	if err := a.GrantRole(ctx, &only.ID, second.ID, users.RoleAdmin); err != nil {
		t.Fatal(err)
	}
	if err := a.RevokeRole(ctx, &second.ID, only.ID, users.RoleAdmin); err != nil {
		t.Fatalf("with two admins: %v", err)
	}
}

func TestDisableRevokesSessionsAndAudits(t *testing.T) {
	pool := testdb.Fresh(t)
	ctx := context.Background()
	a := &admin.Admin{Pool: pool}
	boss, target := mkUser(t, pool), mkUser(t, pool)
	s := auth.New(pool)
	for i := 0; i < 2; i++ {
		if _, err := s.CreateSession(ctx, target.ID, "test", "127.0.0.1"); err != nil {
			t.Fatal(err)
		}
	}
	if err := a.SetDisabled(ctx, &boss.ID, target.ID, true); err != nil {
		t.Fatal(err)
	}
	if live, _ := s.Sessions(ctx, target.ID); len(live) != 0 {
		t.Fatalf("sessions survived disable: %d", len(live))
	}
	if err := a.SetDisabled(ctx, &boss.ID, target.ID, false); err != nil {
		t.Fatal(err)
	}
	u, _ := users.Get(ctx, pool, target.ID)
	if u.Disabled() {
		t.Fatal("still disabled")
	}
	if _, err := s.CreateSession(ctx, target.ID, "test", ""); err != nil {
		t.Fatal(err)
	}
	if n, err := a.RevokeSessions(ctx, &boss.ID, target.ID); err != nil || n != 1 {
		t.Fatalf("RevokeSessions = %d, %v", n, err)
	}
	es, _ := audit.List(ctx, pool, target.ID, 10)
	if len(es) != 3 || es[2].Action != audit.UserDisable || es[2].Detail["sessions_revoked"] != float64(2) ||
		es[1].Action != audit.UserEnable || es[0].Action != audit.SessionsRevoke {
		t.Fatalf("audit = %+v", es)
	}
	c, err := a.Stats(ctx)
	if err != nil || c.Users != 2 {
		t.Fatalf("stats = %+v, %v", c, err)
	}
}
