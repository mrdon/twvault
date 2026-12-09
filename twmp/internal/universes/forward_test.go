package universes_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/tw103d/settings"
	"github.com/mrdon/twvault/twmp/internal/db/testdb"
	"github.com/mrdon/twvault/twmp/internal/universes"
)

// A game may fast forward once it is ready and not over and every
// member has played on the game's date, whatever turns they have left,
// in any turn mode or day mode; until then it names who it waits for.
func TestForwardState(t *testing.T) {
	ctx := context.Background()
	s := newService(t, fakeBang)
	owner, player := newUser(t, s), newUser(t, s)
	id, err := s.Create(ctx, owner, universes.Spec{Name: "Solo", Visibility: universes.Public, Settings: settings.Values{}})
	if err != nil {
		t.Fatal(err)
	}
	waitDone(t, s, id, 10*time.Second)
	ownerHandle, playerHandle := "ff-"+testdb.Unique(), "ff-"+testdb.Unique()
	for who, h := range map[string]string{owner: ownerHandle, player: playerHandle} {
		if _, err := s.Pool.Exec(ctx, `UPDATE users SET handle = $2 WHERE id = $1`, who, h); err != nil {
			t.Fatal(err)
		}
	}
	today := time.Date(2026, 12, 8, 23, 0, 0, 0, time.Local)
	state := func() universes.Forward {
		t.Helper()
		f, err := universes.ForwardState(ctx, s.Pool, id, today)
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := s.Pool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	played := func(who string, day time.Time) {
		exec(`UPDATE universe_members SET out_day = $3 WHERE universe_id = $1 AND user_id = $2`, id, who,
			time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC))
	}

	if f := state(); f.Due() || !f.Open || !slices.Equal(f.Waiting, []string{ownerHandle}) {
		t.Errorf("before anyone played: %+v", f)
	}
	played(owner, today.AddDate(0, 0, -1))
	if state().Due() {
		t.Error("due for yesterday's call")
	}
	played(owner, today)
	if !state().Due() {
		t.Fatal("solo player played today: not due")
	}

	// Every member must have played.
	if err := universes.Join(ctx, s.Pool, id, player); err != nil {
		t.Fatal(err)
	}
	if f := state(); f.Due() || !slices.Equal(f.Waiting, []string{playerHandle}) {
		t.Errorf("a player who hasn't played today: %+v", f)
	}
	played(player, today)
	for _, mode := range []string{
		`day_ends = 'all_done'`, `day_ends = 'midnight', turn_mode = 'rolling'`, `turn_mode = 'classic'`,
	} {
		exec(`UPDATE universes SET `+mode+` WHERE id = $1`, id)
		if !state().Due() {
			t.Errorf("everyone played, %s: not due", mode)
		}
	}
	if err := universes.SetForward(ctx, s.Pool, id, false); err != nil {
		t.Fatal(err)
	}
	if f := state(); f.Due() || f.Open {
		t.Errorf("creator turned it off: %+v", f)
	}
	if err := universes.SetForward(ctx, s.Pool, id, true); err != nil {
		t.Fatal(err)
	}
	exec(`UPDATE universes SET ended_at = now() WHERE id = $1`, id)
	if f := state(); f.Due() || f.Open {
		t.Errorf("game over: %+v", f)
	}
	if _, err := universes.ForwardState(ctx, s.Pool, "00000000-0000-0000-0000-000000000000", today); !errors.Is(err, universes.ErrNotFound) {
		t.Errorf("no such game: %v", err)
	}
}

// The page's idea of the game's date: the host's plus the saved offset,
// or a hot seat game's own day.
func TestGameToday(t *testing.T) {
	now := time.Date(2026, 12, 8, 10, 0, 0, 0, time.Local)
	u := &universes.Universe{DayOffset: 2}
	if got := u.GameToday(now); got.Format("2006-01-02") != "2026-12-10" {
		t.Errorf("midnight game: %v", got)
	}
	day, started := time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC), now.Add(-time.Hour)
	u = &universes.Universe{DayEnds: universes.DayAllDone, DayHours: 24, GameDay: &day, DayStartedAt: &started, DayOffset: 2}
	if got := u.GameToday(now); got.Format("2006-01-02") != "2027-03-01" {
		t.Errorf("hot seat game: %v", got)
	}
}
