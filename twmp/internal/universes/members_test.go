package universes_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/mrdon/twvault/twmp/internal/universes"
	"github.com/mrdon/twvault/twmp/internal/users"
)

// A member's trader keeps the name they joined with: 1.03d knows a
// trader only by it, so a later handle change mustn't make them a
// stranger in their own game.
func TestTraderNameFixedOnJoin(t *testing.T) {
	ctx := context.Background()
	s := newService(t, fakeBang)
	owner, player := newUser(t, s), newUser(t, s)
	id, err := s.Create(ctx, owner, universes.Spec{Name: "Names", Visibility: universes.Public})
	if err != nil {
		t.Fatal(err)
	}
	waitDone(t, s, id, 10*time.Second)
	if err := universes.Join(ctx, s.Pool, id, player); err != nil {
		t.Fatal(err)
	}
	name := func(who string) string {
		t.Helper()
		var n string
		if err := s.Pool.QueryRow(ctx, `SELECT trader_name FROM universe_members
			WHERE universe_id = $1 AND user_id = $2`, id, who).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	before := name(player)
	if before == "" {
		t.Fatal("no trader name on joining")
	}
	if _, err := users.SetHandle(ctx, s.Pool, player, "Renamed"+player[:6]); err != nil {
		t.Fatal(err)
	}
	if got := name(player); got != before {
		t.Errorf("trader name changed with the handle: %q, was %q", got, before)
	}
	if name(owner) == "" {
		t.Error("the owner has no trader name")
	}
}

// A game that has ended takes no new players.
func TestJoinEndedGame(t *testing.T) {
	ctx := context.Background()
	s := newService(t, fakeBang)
	owner, late := newUser(t, s), newUser(t, s)
	id, err := s.Create(ctx, owner, universes.Spec{Name: "Ended", Visibility: universes.Public})
	if err != nil {
		t.Fatal(err)
	}
	waitDone(t, s, id, 10*time.Second)
	// It played its 5 days, and the last has ended.
	if _, err := s.Pool.Exec(ctx, `UPDATE universes SET victory = '{"days": 5, "targets": []}', days_played = 5,
			last_day = current_date - 1, last_day_ends = now() - interval '1 minute' WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if err := universes.Join(ctx, s.Pool, id, late); !errors.Is(err, universes.ErrOver) {
		t.Errorf("joining an ended game: %v", err)
	}
	u, err := universes.Get(ctx, s.Pool, id, late)
	if err != nil {
		t.Fatal(err)
	}
	if u.Role != "" || !u.Over() {
		t.Errorf("role %q, over %v", u.Role, u.Over())
	}
}
