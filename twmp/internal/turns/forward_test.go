package turns

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/game"
	"github.com/mrdon/twvault/twmp/internal/db/testdb"
	"github.com/mrdon/twvault/twmp/internal/universes"
)

// setOut records that the member ran out of turns on the game date day.
func setOut(t *testing.T, svc *Service, universeID, userID string, day time.Time) {
	t.Helper()
	if _, err := svc.Pool.Exec(context.Background(), `UPDATE universe_members SET out_day = $3
		WHERE universe_id = $1 AND user_id = $2`, universeID, userID, calendarDate(day)); err != nil {
		t.Fatal(err)
	}
}

// A call's save writes down the game's day offset, and the day the
// player ran out on when the call showed whether they had turns; a call
// that showed nothing keeps what was there.
func TestSaveRecordsOutDay(t *testing.T) {
	ctx := context.Background()
	pool := testdb.Open(t)
	owner, _ := newPlayer(t, pool)
	id := newUniverse(t, pool, "universes/x/initial.zip", owner)
	day := calendarDate(time.Date(2026, 12, 8, 15, 0, 0, 0, time.Local))
	save := func(d dayRecord) (out *time.Time, offset int) {
		t.Helper()
		l, err := take(ctx, pool, id, owner, time.Minute)
		if err != nil {
			t.Fatal(err)
		}
		key, err := l.nextSnapshotKey(ctx, pool)
		if err != nil {
			t.Fatal(err)
		}
		if err := l.finish(ctx, pool, key, nil, nil, nil, false, callLog{}, d); err != nil {
			t.Fatal(err)
		}
		if err := pool.QueryRow(ctx, `SELECT m.out_day, u.day_offset FROM universe_members m
			JOIN universes u ON u.id = m.universe_id WHERE m.universe_id = $1`, id).Scan(&out, &offset); err != nil {
			t.Fatal(err)
		}
		return out, offset
	}
	if out, offset := save(dayRecord{offset: 2, known: true, out: &day}); out == nil || !out.Equal(day) || offset != 2 {
		t.Errorf("out of turns: %v, offset %d", out, offset)
	}
	if out, _ := save(dayRecord{offset: 2}); out == nil {
		t.Error("a call that showed nothing cleared the out day")
	}
	if out, _ := save(dayRecord{offset: 2, known: true}); out != nil {
		t.Errorf("ended with turns, still out on %v", out)
	}
}

// A classic game fast forwards only once every member is out of turns on
// the game's date and nobody holds the game; it plays the rivals' rest
// of the day, runs the night on the next date, saves, audits and
// releases the turn.
func TestFastForward(t *testing.T) {
	svc, key := realService(t)
	ctx := context.Background()
	owner, _ := newPlayer(t, svc.Pool)
	player, _ := newPlayer(t, svc.Pool)
	id := newUniverse(t, svc.Pool, key, owner, player)
	hook := &fakeRivals{due: true}
	svc.Rivals = hook
	today := time.Now()

	// A stranger can't; nor can a member while another still has turns.
	stranger, _ := newPlayer(t, svc.Pool)
	if err := svc.FastForward(ctx, id, stranger); !errors.Is(err, ErrNotMember) {
		t.Errorf("stranger: %v", err)
	}
	setOut(t, svc, id, owner, today)
	if err := svc.FastForward(ctx, id, owner); !errors.Is(err, ErrNoForward) {
		t.Errorf("player still has turns: %v", err)
	}
	setOut(t, svc, id, player, today)

	// Not while someone holds the game.
	l, err := take(ctx, svc.Pool, id, player, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.FastForward(ctx, id, owner); !errors.Is(err, ErrBusy) {
		t.Errorf("held: %v", err)
	}
	if err := l.release(ctx, svc.Pool); err != nil {
		t.Fatal(err)
	}
	if hook.played != 0 {
		t.Fatalf("rivals played %d times before the day could turn", hook.played)
	}

	if err := svc.FastForward(ctx, id, owner); err != nil {
		t.Fatal(err)
	}
	if hook.played != 1 || !hook.last.Rest || hook.last.Ahead != 0 {
		t.Errorf("rivals: played %d, rest %v, ahead %v; want once, the rest of the day", hook.played, hook.last.Rest, hook.last.Ahead)
	}
	var latest string
	var offset, held, audited int
	if err := svc.Pool.QueryRow(ctx, `SELECT coalesce(latest_blob, ''), day_offset,
			(SELECT count(*) FROM universe_turns WHERE universe_id = $1),
			(SELECT count(*) FROM audit_log WHERE action = 'game.forward' AND actor_id = $2 AND detail->>'id' = $1::text)
		FROM universes WHERE id = $1`, id, owner).Scan(&latest, &offset, &held, &audited); err != nil {
		t.Fatal(err)
	}
	if latest == "" || offset != 1 || held != 0 || audited != 1 {
		t.Errorf("after: latest %q offset %d held %d audited %d", latest, offset, held, audited)
	}
	dir := restored(t, svc, latest)
	if game.DayOffset(dir) != 1 || !game.MaintainedToday(dir) {
		t.Errorf("saved game: offset %d, night run %v", game.DayOffset(dir), game.MaintainedToday(dir))
	}

	// The new day hasn't been played: no second one yet.
	if err := svc.FastForward(ctx, id, owner); !errors.Is(err, ErrNoForward) {
		t.Errorf("second fast forward: %v", err)
	}
	u, err := universes.Get(ctx, svc.Pool, id, owner)
	if err != nil {
		t.Fatal(err)
	}
	if ok, _ := universes.ForwardDue(ctx, svc.Pool, id, u.HostToday(time.Now())); ok {
		t.Error("the page would offer another fast forward")
	}
}

// A rolling game fast forwards once everyone's last call ran out, on any
// day: the rivals get a day's grant, the players' grant clocks move back
// a day, and nobody is out of the new day.
func TestFastForwardRolling(t *testing.T) {
	svc, key := realService(t)
	ctx := context.Background()
	owner, _ := newPlayer(t, svc.Pool)
	id := newUniverse(t, svc.Pool, key, owner)
	hook := &fakeRivals{due: true}
	svc.Rivals = hook
	granted := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	if _, err := svc.Pool.Exec(ctx, `UPDATE universes SET turn_mode = 'rolling' WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Pool.Exec(ctx, `UPDATE universe_members SET turns_granted_at = $2 WHERE universe_id = $1`,
		id, granted); err != nil {
		t.Fatal(err)
	}
	setOut(t, svc, id, owner, time.Now().AddDate(0, 0, -2))
	if err := svc.FastForward(ctx, id, owner); err != nil {
		t.Fatal(err)
	}
	if !hook.last.Rest || hook.last.Ahead != 24*time.Hour {
		t.Errorf("rivals: rest %v, ahead %v; want a day's grant", hook.last.Rest, hook.last.Ahead)
	}
	var at time.Time
	var out *time.Time
	if err := svc.Pool.QueryRow(ctx, `SELECT turns_granted_at, out_day FROM universe_members WHERE universe_id = $1`,
		id).Scan(&at, &out); err != nil {
		t.Fatal(err)
	}
	if !at.Equal(granted.Add(-24*time.Hour)) || out != nil {
		t.Errorf("grant clock %v (want a day before %v), out %v", at, granted, out)
	}
	if err := svc.FastForward(ctx, id, owner); !errors.Is(err, ErrNoForward) {
		t.Errorf("a second fast forward without a call: %v", err)
	}
}
