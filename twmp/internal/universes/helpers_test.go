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
// their own, which counts only while the game allows helpers.
func TestHelperChoices(t *testing.T) {
	ctx := context.Background()
	s := newService(t, fakeBang)
	owner, player, stranger := newUser(t, s), newUser(t, s), newUser(t, s)
	spec := func(allow bool) universes.Spec {
		return universes.Spec{Name: "Helpers", Visibility: universes.Public, Settings: settings.Values{},
			AllowHelpers: allow}
	}
	off, err := s.Create(ctx, owner, spec(false))
	if err != nil {
		t.Fatal(err)
	}
	if u := waitDone(t, s, off, 10*time.Second); u.AllowHelpers {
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
	// Until they choose, a player plays through the first helper on offer.
	if u := get(player); !u.AllowHelpers || u.Helper != "" || u.PlayHelper() != "twhelp" {
		t.Fatalf("a new player doesn't default to TW Helper: %+v", u)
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

	// Turning helpers off overrides the choice but keeps it.
	if err := universes.SetAllowHelpers(ctx, s.Pool, id, false); err != nil {
		t.Fatal(err)
	}
	if u := get(player); u.AllowHelpers || u.PlayHelper() != "" || u.Helper != "twhelp" {
		t.Errorf("after disallowing: allow %v play %q chosen %q", u.AllowHelpers, u.PlayHelper(), u.Helper)
	}
	if err := universes.SetAllowHelpers(ctx, s.Pool, id, true); err != nil {
		t.Fatal(err)
	}
	if u := get(player); u.PlayHelper() != "twhelp" {
		t.Errorf("after allowing again: %q", u.PlayHelper())
	}
	if err := universes.SetHelper(ctx, s.Pool, id, player, ""); err != nil {
		t.Fatal(err)
	}
	if u := get(player); u.PlayHelper() != "" {
		t.Errorf("after choosing none: %q", u.PlayHelper())
	}
}
