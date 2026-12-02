package users_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/mrdon/twvault/twmp/internal/db/testdb"
	"github.com/mrdon/twvault/twmp/internal/users"
)

func TestNormalizeHandle(t *testing.T) {
	cases := []struct {
		in, want string
		err      error
	}{
		{"Zed", "Zed", nil},
		{"  Dread   Pirate ", "Dread Pirate", nil},
		{"k.e-s_t3", "k.e-s_t3", nil},
		{"Z", "", users.ErrHandleInvalid},
		{strings.Repeat("a", 21), "", users.ErrHandleInvalid},
		{"3zed", "", users.ErrHandleInvalid},
		{"zed!", "", users.ErrHandleInvalid},
		{"Zéd", "", users.ErrHandleInvalid},
		{"SysOp", "", users.ErrHandleReserved},
	}
	for _, c := range cases {
		got, err := users.NormalizeHandle(c.in)
		if got != c.want || !errors.Is(err, c.err) {
			t.Errorf("NormalizeHandle(%q) = %q, %v; want %q, %v", c.in, got, err, c.want, c.err)
		}
	}
}

func TestNormalizeEmail(t *testing.T) {
	if e, ok := users.NormalizeEmail("  Zed@Example.COM "); !ok || e != "zed@example.com" {
		t.Errorf("got %q %v", e, ok)
	}
	for _, bad := range []string{"", "zed", "@example.com", "zed@", "zed@localhost", "a b@example.com"} {
		if _, ok := users.NormalizeEmail(bad); ok {
			t.Errorf("NormalizeEmail(%q) accepted", bad)
		}
	}
}

func TestHandleUniqueIgnoringCase(t *testing.T) {
	pool := testdb.Open(t)
	ctx := context.Background()
	u1, err := users.Create(ctx, pool, "a-"+testdb.Unique()+"@example.com", "", "")
	if err != nil {
		t.Fatal(err)
	}
	u2, err := users.Create(ctx, pool, "b-"+testdb.Unique()+"@example.com", "", "")
	if err != nil {
		t.Fatal(err)
	}
	handle := "Zed" + testdb.Unique()
	if _, err := users.SetHandle(ctx, pool, u1.ID, handle); err != nil {
		t.Fatal(err)
	}
	if _, err := users.SetHandle(ctx, pool, u2.ID, strings.ToUpper(handle)); !errors.Is(err, users.ErrHandleTaken) {
		t.Fatalf("second user took %q: err = %v", strings.ToUpper(handle), err)
	}
	// Changing your own handle's case is fine.
	if _, err := users.SetHandle(ctx, pool, u1.ID, strings.ToLower(handle)); err != nil {
		t.Fatalf("recasing own handle: %v", err)
	}
	got, err := users.Get(ctx, pool, u1.ID)
	if err != nil || got.Handle != strings.ToLower(handle) {
		t.Fatalf("Get = %+v, %v", got, err)
	}
}

func TestCreateAndFindByEmail(t *testing.T) {
	pool := testdb.Open(t)
	ctx := context.Background()
	email := "Find-" + testdb.Unique() + "@Example.com"
	u, err := users.Create(ctx, pool, email, "Don", "")
	if err != nil {
		t.Fatal(err)
	}
	got, err := users.ByVerifiedEmail(ctx, pool, strings.ToUpper(email))
	if err != nil || got.ID != u.ID || got.Email != strings.ToLower(email) {
		t.Fatalf("ByVerifiedEmail = %+v, %v", got, err)
	}
	found, err := users.Search(ctx, pool, email[:12], 10, 0)
	if err != nil || len(found) != 1 || found[0].ID != u.ID {
		t.Fatalf("Search = %v, %v", found, err)
	}
	if _, err := users.ByEmail(ctx, pool, "nobody-"+testdb.Unique()+"@example.com"); !errors.Is(err, users.ErrNotFound) {
		t.Fatalf("unknown email: %v", err)
	}
}
