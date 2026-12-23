package turns

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/game"
	"github.com/mrdon/twvault/twmp/internal/db/testdb"
	"github.com/mrdon/twvault/twmp/internal/universes"
	"github.com/mrdon/twvault/twmp/internal/victory"
)

// setPlayed records that the member last played on the game date day.
func setPlayed(t *testing.T, svc *Service, universeID, userID string, day time.Time) {
	t.Helper()
	if _, err := svc.Pool.Exec(context.Background(), `UPDATE universe_members SET out_day = $3
		WHERE universe_id = $1 AND user_id = $2`, universeID, userID, calendarDate(day)); err != nil {
		t.Fatal(err)
	}
}

// A call's save writes down the game's day offset and the game date the
// player played on; a save that doesn't know it keeps what was there.
func TestSaveRecordsPlayedDay(t *testing.T) {
	ctx := context.Background()
	pool := testdb.Open(t)
	owner, _ := newPlayer(t, pool)
	id := newUniverse(t, pool, "universes/x/initial.zip", owner)
	day := calendarDate(time.Date(2026, 12, 8, 15, 0, 0, 0, time.Local))
	save := func(d dayRecord) (played *time.Time, offset int) {
		t.Helper()
		l, err := take(ctx, pool, id, owner, time.Minute, 0)
		if err != nil {
			t.Fatal(err)
		}
		key, err := l.nextSnapshotKey(ctx, pool)
		if err != nil {
			t.Fatal(err)
		}
		if err := l.finish(ctx, pool, key, nil, nil, nil, false, callLog{}, d, nil); err != nil {
			t.Fatal(err)
		}
		if err := pool.QueryRow(ctx, `SELECT m.out_day, u.day_offset FROM universe_members m
			JOIN universes u ON u.id = m.universe_id WHERE m.universe_id = $1`, id).Scan(&played, &offset); err != nil {
			t.Fatal(err)
		}
		return played, offset
	}
	if played, offset := save(dayRecord{offset: 2, played: &day}); played == nil || !played.Equal(day) || offset != 2 {
		t.Errorf("played: %v, offset %d", played, offset)
	}
	if played, _ := save(dayRecord{offset: 2}); played == nil || !played.Equal(day) {
		t.Errorf("a save without the date changed it to %v", played)
	}
}

// A classic game fast forwards only once every member has played on the
// game's date (turns left don't matter) and nobody holds the game; it plays the rivals' rest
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
	today := gameNow(t, svc, key)

	// A stranger can't; nor can a member while another hasn't played.
	stranger, _ := newPlayer(t, svc.Pool)
	if err := svc.FastForward(ctx, id, stranger, nil); !errors.Is(err, ErrNotMember) {
		t.Errorf("stranger: %v", err)
	}
	setPlayed(t, svc, id, owner, today)
	if err := svc.FastForward(ctx, id, owner, nil); !errors.Is(err, ErrNoForward) {
		t.Errorf("a player hasn't played today: %v", err)
	}
	setPlayed(t, svc, id, player, today)

	// Not while someone holds the game.
	l, err := take(ctx, svc.Pool, id, player, time.Minute, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.FastForward(ctx, id, owner, nil); !errors.Is(err, ErrBusy) {
		t.Errorf("held: %v", err)
	}
	if err := l.release(ctx, svc.Pool); err != nil {
		t.Fatal(err)
	}
	if hook.played != 0 {
		t.Fatalf("rivals played %d times before the day could turn", hook.played)
	}

	if err := svc.FastForward(ctx, id, owner, nil); err != nil {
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
	dir := restored(t, svc, latest)
	// The game's whole distance from the host's date: its era too.
	if latest == "" || offset != game.Era(dir)+1 || held != 0 || audited != 1 {
		t.Errorf("after: latest %q offset %d held %d audited %d", latest, offset, held, audited)
	}
	if game.DayOffset(dir) != 1 || !game.MaintainedToday(dir) {
		t.Errorf("saved game: offset %d, night run %v", game.DayOffset(dir), game.MaintainedToday(dir))
	}

	// The new day hasn't been played: no second one yet.
	if err := svc.FastForward(ctx, id, owner, nil); !errors.Is(err, ErrNoForward) {
		t.Errorf("second fast forward: %v", err)
	}
	u, err := universes.Get(ctx, svc.Pool, id, owner)
	if err != nil {
		t.Fatal(err)
	}
	if f, _ := universes.ForwardState(ctx, svc.Pool, id, u.GameToday(time.Now())); f.Due() || len(f.Waiting) != 2 {
		t.Error("the page would offer another fast forward")
	}
}

// A fast forward past the last day settles the game before it returns:
// the player's page has the result as soon as the day has advanced.
func TestFastForwardSettlesLastDay(t *testing.T) {
	svc, key := realService(t)
	ctx := context.Background()
	owner, _ := newPlayer(t, svc.Pool)
	id := newUniverse(t, svc.Pool, key, owner)
	svc.Referee = &victory.Referee{Pool: svc.Pool}
	if _, err := svc.Pool.Exec(ctx, `UPDATE universes SET victory = '{"days": 7, "targets": null}', day_ends = 'midnight',
			days_played = 7, last_day = $2, last_day_ends = now() + interval '1 day' WHERE id = $1`,
		id, calendarDate(gameNow(t, svc, key))); err != nil {
		t.Fatal(err)
	}
	setPlayed(t, svc, id, owner, gameNow(t, svc, key))
	if err := svc.FastForward(ctx, id, owner, nil); err != nil {
		t.Fatal(err)
	}
	if res, err := victory.GameResult(ctx, svc.Pool, id); err != nil || res == nil || !res.Awaiting() {
		t.Errorf("result after the last day: %+v %v", res, err)
	}
}

// A rolling game fast forwards the same way: the rivals get a day's
// grant, the players' grant clocks move back a day, and nobody has
// played the new day.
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
	setPlayed(t, svc, id, owner, gameNow(t, svc, key))
	if err := svc.FastForward(ctx, id, owner, nil); err != nil {
		t.Fatal(err)
	}
	if !hook.last.Rest || hook.last.Ahead != 24*time.Hour {
		t.Errorf("rivals: rest %v, ahead %v; want a day's grant", hook.last.Rest, hook.last.Ahead)
	}
	var at time.Time
	if err := svc.Pool.QueryRow(ctx, `SELECT turns_granted_at FROM universe_members WHERE universe_id = $1`,
		id).Scan(&at); err != nil {
		t.Fatal(err)
	}
	if !at.Equal(granted.Add(-24 * time.Hour)) {
		t.Errorf("grant clock %v (want a day before %v)", at, granted)
	}
	if err := svc.FastForward(ctx, id, owner, nil); !errors.Is(err, ErrNoForward) {
		t.Errorf("a second fast forward without a call: %v", err)
	}
}

// A hot seat game fast forwards the same way, and moves its own day on
// with its pinned calendar.
func TestFastForwardHotSeat(t *testing.T) {
	svc, key := realService(t)
	ctx := context.Background()
	owner, _ := newPlayer(t, svc.Pool)
	id := newUniverse(t, svc.Pool, key, owner)
	svc.Rivals = &fakeRivals{due: true}
	unpinned := gameNow(t, svc, key)
	day := calendarDate(unpinned.AddDate(0, 0, 3))
	if _, err := svc.Pool.Exec(ctx, `UPDATE universes SET day_ends = 'all_done', game_day = $2, day_started_at = now()
		WHERE id = $1`, id, day); err != nil {
		t.Fatal(err)
	}
	setPlayed(t, svc, id, owner, unpinned)
	if err := svc.FastForward(ctx, id, owner, nil); !errors.Is(err, ErrNoForward) {
		t.Errorf("played on the host's date, not the game's: %v", err)
	}
	setPlayed(t, svc, id, owner, day)
	if err := svc.FastForward(ctx, id, owner, nil); err != nil {
		t.Fatal(err)
	}
	var gameDay time.Time
	var latest string
	if err := svc.Pool.QueryRow(ctx, `SELECT game_day, latest_blob FROM universes WHERE id = $1`, id).
		Scan(&gameDay, &latest); err != nil {
		t.Fatal(err)
	}
	next := day.AddDate(0, 0, 1)
	if !gameDay.Equal(next) {
		t.Errorf("game day %v, want %v", gameDay, next)
	}
	pinned, ok := game.PinnedDay(restored(t, svc, latest))
	if !ok || calendarDate(pinned) != next {
		t.Errorf("saved calendar pinned %v %v, want %v", pinned, ok, next)
	}
}
