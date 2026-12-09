package universes_test

import (
	"context"
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/tw103d/settings"
	"github.com/mrdon/twvault/twmp/internal/universes"
)

// A game may fast forward once it is ready and not over and every
// member ran out of turns: on the game's date in a classic, midnight
// game, at their last call in a rolling one; never in a game whose day
// ends when everyone's done.
func TestForwardDue(t *testing.T) {
	ctx := context.Background()
	s := newService(t, fakeBang)
	owner, player := newUser(t, s), newUser(t, s)
	id, err := s.Create(ctx, owner, universes.Spec{Name: "Solo", Visibility: universes.Public, Settings: settings.Values{}})
	if err != nil {
		t.Fatal(err)
	}
	waitDone(t, s, id, 10*time.Second)
	today := time.Date(2026, 12, 8, 23, 0, 0, 0, time.Local)
	due := func() bool {
		t.Helper()
		ok, err := universes.ForwardDue(ctx, s.Pool, id, today)
		if err != nil {
			t.Fatal(err)
		}
		return ok
	}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := s.Pool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	out := func(who string, day time.Time) {
		exec(`UPDATE universe_members SET out_day = $3 WHERE universe_id = $1 AND user_id = $2`, id, who,
			time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC))
	}

	if due() {
		t.Error("due before anyone ran out")
	}
	out(owner, today.AddDate(0, 0, -1))
	if due() {
		t.Error("due for yesterday's turns")
	}
	out(owner, today)
	if !due() {
		t.Fatal("solo player out of turns: not due")
	}

	// Every member must be out.
	if err := universes.Join(ctx, s.Pool, id, player); err != nil {
		t.Fatal(err)
	}
	if due() {
		t.Error("due with a player who hasn't played today")
	}
	out(player, today)
	if !due() {
		t.Error("everyone out: not due")
	}

	// Not in a game whose day ends when everyone's done: it already has.
	exec(`UPDATE universes SET day_ends = 'all_done' WHERE id = $1`, id)
	if due() {
		t.Error("due in an all-done game")
	}
	// Rolling: out at the last call, on any day; not once a fast
	// forward has cleared it.
	exec(`UPDATE universes SET day_ends = 'midnight', turn_mode = 'rolling' WHERE id = $1`, id)
	out(owner, today.AddDate(0, 0, -3))
	if !due() {
		t.Error("rolling, everyone out: not due")
	}
	exec(`UPDATE universe_members SET out_day = NULL WHERE universe_id = $1 AND user_id = $2`, id, player)
	if due() {
		t.Error("rolling, a player not out: due")
	}
	out(player, today)
	exec(`UPDATE universes SET turn_mode = 'classic', ended_at = now() WHERE id = $1`, id)
	if due() {
		t.Error("due in a game that's over")
	}
}

// The page's idea of the game's date: the host's plus the saved offset.
func TestHostToday(t *testing.T) {
	u := &universes.Universe{DayOffset: 2}
	now := time.Date(2026, 12, 8, 10, 0, 0, 0, time.Local)
	if got := u.HostToday(now); got.Format("2006-01-02") != "2026-12-10" {
		t.Errorf("HostToday %v", got)
	}
}
