package universes_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/tw103d/settings"
	"github.com/mrdon/twvault/twmp/internal/universes"
)

// Helpers are off unless the creator allows them; each member then picks
// their own period helper, which counts only while the game allows them.
// Kelvin Helper is allowed apart from them.
func TestHelperChoices(t *testing.T) {
	ctx := context.Background()
	s := newService(t, fakeBang)
	owner, player, stranger := newUser(t, s), newUser(t, s), newUser(t, s)
	spec := func(allow bool) universes.Spec {
		return universes.Spec{Name: "Helpers", Visibility: universes.Public, Settings: settings.Values{},
			AllowHelpers: allow, AllowAssist: allow}
	}
	off, err := s.Create(ctx, owner, spec(false))
	if err != nil {
		t.Fatal(err)
	}
	if u := waitDone(t, s, off, 10*time.Second); u.AllowHelpers || u.AllowAssist {
		t.Error("helpers allowed by default")
	}
	id, err := s.Create(ctx, owner, spec(true))
	if err != nil {
		t.Fatal(err)
	}
	waitDone(t, s, id, 10*time.Second)
	if err := universes.Join(ctx, s.Pool, id, player); err != nil {
		t.Fatal(err)
	}
	get := func(who string) *universes.Universe {
		t.Helper()
		u, err := universes.Get(ctx, s.Pool, id, who)
		if err != nil {
			t.Fatal(err)
		}
		return u
	}
	// Until they choose, a player calls direct, with Kelvin Helper...
	if u := get(player); !u.AllowHelpers || !u.AllowAssist || u.Helper != "" || u.PlayHelper() != "" {
		t.Fatalf("a new player doesn't default to Kelvin Helper: %+v", u)
	}
	// ...or, where it isn't allowed, plays through the first helper on offer.
	if err := universes.SetHelpers(ctx, s.Pool, id, universes.Helpers{Period: true}); err != nil {
		t.Fatal(err)
	}
	if u := get(player); u.PlayHelper() != "twhelp" {
		t.Fatalf("a new player doesn't default to TW Helper: %q", u.PlayHelper())
	}
	if err := universes.SetHelpers(ctx, s.Pool, id, universes.Helpers{Period: true, Assist: true}); err != nil {
		t.Fatal(err)
	}
	if err := universes.SetHelper(ctx, s.Pool, id, player, "twhelp"); err != nil {
		t.Fatal(err)
	}
	if u := get(player); u.PlayHelper() != "twhelp" {
		t.Errorf("player's helper = %q", u.PlayHelper())
	}
	if u := get(owner); u.Helper != "" {
		t.Errorf("the choice is per player; owner has %q", u.Helper)
	}
	if err := universes.SetHelper(ctx, s.Pool, id, player, "telix"); !errors.Is(err, universes.ErrNoSuchHelper) {
		t.Errorf("unknown helper: %v", err)
	}
	if err := universes.SetHelper(ctx, s.Pool, id, stranger, "twhelp"); !errors.Is(err, universes.ErrNotFound) {
		t.Errorf("non-member: %v", err)
	}

	// Turning period helpers off overrides the choice but keeps it, and
	// leaves Kelvin Helper as it was.
	if err := universes.SetHelpers(ctx, s.Pool, id, universes.Helpers{Assist: true}); err != nil {
		t.Fatal(err)
	}
	if u := get(player); u.AllowHelpers || !u.AllowAssist || u.PlayHelper() != "" || u.Helper != "twhelp" {
		t.Errorf("after disallowing: allow %v assist %v play %q chosen %q", u.AllowHelpers, u.AllowAssist, u.PlayHelper(), u.Helper)
	}
	// Kelvin Helper alone can be switched off.
	if err := universes.SetHelpers(ctx, s.Pool, id, universes.Helpers{Period: true}); err != nil {
		t.Fatal(err)
	}
	if u := get(player); !u.AllowHelpers || u.AllowAssist || u.PlayHelper() != "twhelp" {
		t.Errorf("after allowing again without Kelvin Helper: allow %v assist %v play %q", u.AllowHelpers, u.AllowAssist, u.PlayHelper())
	}
	if err := universes.SetHelpers(ctx, s.Pool, "00000000-0000-0000-0000-000000000000", universes.Helpers{}); !errors.Is(err, universes.ErrNotFound) {
		t.Errorf("no such game: %v", err)
	}
	if err := universes.SetHelper(ctx, s.Pool, id, player, ""); err != nil {
		t.Fatal(err)
	}
	if u := get(player); u.PlayHelper() != "" {
		t.Errorf("after choosing none: %q", u.PlayHelper())
	}
}
