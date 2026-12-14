package turns

import (
	"context"
	"testing"
	"time"

	"github.com/mrdon/twvault/twmp/internal/db/testdb"
	"github.com/mrdon/twvault/twmp/internal/victory"
)

// A game's length counts days played: a save on a new game date counts
// one, more saves that day don't, and a week nobody played counts
// nothing. A game that has played its length is over once its last
// day ends on the host's clock (it turns at midnight); one without an
// end never is.
func TestDaysPlayed(t *testing.T) {
	ctx := context.Background()
	pool := testdb.Open(t)
	owner, _ := newPlayer(t, pool)
	id := newUniverse(t, pool, "universes/x/initial.zip", owner)
	if _, err := pool.Exec(ctx, `UPDATE universes SET victory = '{"days": 3, "targets": []}' WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	save := func(day time.Time) {
		t.Helper()
		d := calendarDate(day)
		l, err := take(ctx, pool, id, owner, time.Minute, 0)
		if err != nil {
			t.Fatal(err)
		}
		key, err := l.nextSnapshotKey(ctx, pool)
		if err != nil {
			t.Fatal(err)
		}
		if err := l.finish(ctx, pool, key, nil, nil, nil, false, callLog{}, dayRecord{played: &d}, nil); err != nil {
			t.Fatal(err)
		}
	}
	state := func() (played int, over bool) {
		t.Helper()
		if err := pool.QueryRow(ctx, `SELECT days_played, `+victory.DaysUp("u", "now()")+`
			FROM universes u WHERE id = $1`, id).Scan(&played, &over); err != nil {
			t.Fatal(err)
		}
		return played, over
	}
	today := time.Now()
	save(today.AddDate(0, 0, -10))
	save(today.AddDate(0, 0, -10))
	if n, over := state(); n != 1 || over {
		t.Errorf("one day, twice: %d days played, over %v", n, over)
	}
	save(today.AddDate(0, 0, -3)) // a week nobody played
	if n, over := state(); n != 2 || over {
		t.Errorf("after a week away: %d days played, over %v", n, over)
	}
	save(today)
	if n, over := state(); n != 3 || over {
		t.Errorf("the last day, today: %d days played, over %v; want 3, not over till it ends", n, over)
	}
	// The last day ends at the host's midnight.
	if _, err := pool.Exec(ctx, `UPDATE universes SET last_day_ends = now() - interval '1 second' WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if _, over := state(); !over {
		t.Error("its last day ended, but the game isn't over")
	}
	if _, err := pool.Exec(ctx, `UPDATE universes SET victory = '{"days": 3, "endless": true, "targets": []}' WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if _, over := state(); over {
		t.Error("a game without an end date ended")
	}
}

// A call's game day ends at the host's midnight after it, less the
// days the game's calendar runs ahead.
func TestDayEnds(t *testing.T) {
	day := calendarDate(time.Date(2026, 12, 8, 15, 0, 0, 0, time.Local))
	at := dayRecord{offset: 2, played: &day}.ends()
	if want := time.Date(2026, 12, 7, 0, 0, 0, 0, time.Local); at == nil || !at.Equal(want) {
		t.Errorf("ends %v, want %v", at, want)
	}
	if (dayRecord{offset: 2}).ends() != nil {
		t.Error("a save without a date has an end")
	}
}
