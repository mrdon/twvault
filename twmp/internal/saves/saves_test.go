package saves

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mrdon/twvault/twmp/internal/blob"
	"github.com/mrdon/twvault/twmp/internal/db/testdb"
	"github.com/mrdon/twvault/twmp/internal/users"
)

func newUser(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	ctx := context.Background()
	u, err := users.Create(ctx, pool, "saves-"+testdb.Unique()+"@example.com", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := users.SetHandle(ctx, pool, u.ID, "S"+testdb.Unique()); err != nil {
		t.Fatal(err)
	}
	return u.ID
}

// game is a ready universe with an owner, a player and a rival, its
// initial blob recorded as the Big Bang's save.
type game struct {
	id, owner, player string
	st                *Store
}

func newGame(t *testing.T) *game {
	t.Helper()
	pool := testdb.Open(t)
	ctx := context.Background()
	g := &game{owner: newUser(t, pool), player: newUser(t, pool)}
	g.st = &Store{Pool: pool, Blobs: blob.FS{Dir: t.TempDir()}}
	if err := pool.QueryRow(ctx, `INSERT INTO universes (name, owner_id, created_by, status, initial_blob,
			victory, day_ends)
		VALUES ('Saves test', $1, $1, 'ready', 'x', '{"days": 30}', 'all_done') RETURNING id::text`, g.owner).Scan(&g.id); err != nil {
		t.Fatal(err)
	}
	g.exec(t, `UPDATE universes SET initial_blob = 'universes/' || id || '/initial.zip' WHERE id = $1`)
	g.exec(t, `INSERT INTO universe_members (universe_id, user_id, role) VALUES ($1, $2, 'owner')`, g.owner)
	g.exec(t, `INSERT INTO universe_members (universe_id, user_id) VALUES ($1, $2)`, g.player)
	g.exec(t, `INSERT INTO universe_rivals (universe_id, slot, name, preset) VALUES ($1, 0, 'Rimmer', 'trader')`)
	g.put(t, "universes/"+g.id+"/initial.zip")
	if err := Record(ctx, pool, Saved{UniverseID: g.id, Key: "universes/" + g.id + "/initial.zip", Kind: Bang}); err != nil {
		t.Fatal(err)
	}
	return g
}

func (g *game) exec(t *testing.T, q string, args ...any) {
	t.Helper()
	if _, err := g.st.Pool.Exec(context.Background(), q, append([]any{g.id}, args...)...); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
}

func (g *game) put(t *testing.T, key string) {
	t.Helper()
	if err := g.st.Blobs.Put(context.Background(), key, bytes.NewReader([]byte(key))); err != nil {
		t.Fatal(err)
	}
}

// save does what a call's save does: its records, then the save's row,
// together, with the referee's progress after.
func (g *game) save(t *testing.T, seq int, kind, user string, turns int, progress float64) string {
	t.Helper()
	ctx := context.Background()
	key := fmt.Sprintf("universes/%s/snap-%06d.zip", g.id, seq)
	g.put(t, key)
	tx, err := g.st.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`UPDATE universes SET latest_blob = $2, snapshot_seq = $3, days_played = days_played + 1,
			rival_cursor = rival_cursor + 1, game_day = coalesce(game_day, '2004-01-01') + 1 WHERE id = $1`,
			[]any{g.id, key, seq}},
		{`UPDATE universe_members SET turns_left = $2, out_day = '2004-01-01'::date + $3::int
			WHERE universe_id = $1 AND user_id = $4`, []any{g.id, turns, seq, user}},
		{`UPDATE universe_rivals SET last_run_at = now() WHERE universe_id = $1`, []any{g.id}},
	} {
		if _, err := tx.Exec(ctx, q.sql, q.args...); err != nil {
			t.Fatalf("%s: %v", q.sql, err)
		}
	}
	day := time.Date(2004, 1, 1+seq, 0, 0, 0, 0, time.UTC)
	if err := Record(ctx, tx, Saved{UniverseID: g.id, Key: key, Kind: kind, UserID: user, Day: &day}); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	// The referee, after the save.
	g.exec(t, `INSERT INTO victory_progress (universe_id, user_id, win, share) VALUES ($1, $2, 'money', $3)
		ON CONFLICT (universe_id, user_id, win) DO UPDATE SET share = EXCLUDED.share`, user, progress)
	g.exec(t, `INSERT INTO game_bulletins (universe_id, kind, text) VALUES ($1, 'warn', $2)`, fmt.Sprint("after ", seq))
	g.exec(t, `INSERT INTO game_news (universe_id, day, idx, text) VALUES ($1, 'day', $2, 'news')`, seq)
	if err := Judged(ctx, g.st.Pool, g.id, key); err != nil {
		t.Fatal(err)
	}
	return key
}

func (g *game) scalar(t *testing.T, q string, dst any, args ...any) {
	t.Helper()
	if err := g.st.Pool.QueryRow(context.Background(), q, append([]any{g.id}, args...)...).Scan(dst); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
}

func TestListAndLabel(t *testing.T) {
	g := newGame(t)
	ctx := context.Background()
	g.save(t, 1, Call, g.player, 50, 0.1)
	g.save(t, 2, Rivals, g.player, 50, 0.1)
	g.save(t, 3, Forward, g.owner, 40, 0.2)
	list, err := List(ctx, g.st.Pool, g.id, 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, s := range list {
		got = append(got, fmt.Sprintf("%d %s %v %v", s.Seq, s.Kind, s.Loadable, s.Current))
		if s.Day == nil || s.SavedAt == nil {
			t.Errorf("save %d has no day or time", s.Seq)
		}
	}
	want := []string{"3 forward true true", "2 rivals true false", "1 call true false", "0 bang true false"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("list = %q, want %q", got, want)
	}
	if page, _ := List(ctx, g.st.Pool, g.id, 2, 10); len(page) != 2 || page[0].Seq != 1 {
		t.Errorf("before 2: %+v", page)
	}

	if err := SetLabel(ctx, g.st.Pool, g.id, 1, "Before attacking Bob"); err != nil {
		t.Fatal(err)
	}
	if s, err := Get(ctx, g.st.Pool, g.id, 1); err != nil || s.Label != "Before attacking Bob" || s.What() != "Call" {
		t.Errorf("labelled: %+v %v", s, err)
	}
	if err := SetLabel(ctx, g.st.Pool, g.id, 1, string(bytes.Repeat([]byte("x"), 61))); !errors.Is(err, ErrLabel) {
		t.Errorf("a long label: %v", err)
	}
	if err := SetLabel(ctx, g.st.Pool, g.id, 9, "x"); !errors.Is(err, ErrNotFound) {
		t.Errorf("no such save: %v", err)
	}
	if err := SetLabel(ctx, g.st.Pool, g.id, 1, ""); err != nil {
		t.Fatal(err)
	}
	if s, _ := Get(ctx, g.st.Pool, g.id, 1); s.Label != "" {
		t.Errorf("label not cleared: %q", s.Label)
	}

	// A snapshot from before saves were recorded is listed, not loadable.
	g.put(t, fmt.Sprintf("universes/%s/snap-%06d.zip", g.id, 7))
	keys, _ := g.st.Blobs.List(ctx, "universes/"+g.id+"/snap-")
	old, err := Earlier(ctx, g.st.Pool, g.id, keys)
	if err != nil || len(old) != 1 || old[0].Seq != 7 || old[0].Loadable {
		t.Errorf("earlier: %+v %v", old, err)
	}
}

// Loading puts back the game's state at the save and undoes what
// followed, keeps the newer saves, and the next save numbers on.
func TestLoad(t *testing.T) {
	g := newGame(t)
	ctx := context.Background()
	one := g.save(t, 1, Call, g.player, 50, 0.1)
	time.Sleep(10 * time.Millisecond)
	g.save(t, 2, Call, g.player, 20, 0.4)
	g.exec(t, `INSERT INTO game_results (universe_id, winner_id, win, how, text) VALUES ($1, $2, 'money', 'won', 'won')`, g.player)
	g.exec(t, `UPDATE universes SET ended_at = now() WHERE id = $1`)

	if err := g.st.Load(ctx, g.id, 1, g.owner); err != nil {
		t.Fatal(err)
	}
	var latest string
	var played, cursor int
	var ended *time.Time
	if err := g.st.Pool.QueryRow(ctx, `SELECT latest_blob, days_played, rival_cursor, ended_at FROM universes WHERE id = $1`,
		g.id).Scan(&latest, &played, &cursor, &ended); err != nil {
		t.Fatal(err)
	}
	if latest != one || played != 1 || cursor != 1 || ended != nil {
		t.Errorf("universe after load: %s played %d cursor %d ended %v", latest, played, cursor, ended)
	}
	var turns int
	g.scalar(t, `SELECT turns_left FROM universe_members WHERE universe_id = $1 AND user_id = $2`, &turns, g.player)
	var share float64
	g.scalar(t, `SELECT share FROM victory_progress WHERE universe_id = $1 AND user_id = $2`, &share, g.player)
	var results, bulletins, news int
	g.scalar(t, `SELECT count(*) FROM game_results WHERE universe_id = $1`, &results)
	g.scalar(t, `SELECT count(*) FROM game_bulletins WHERE universe_id = $1`, &bulletins)
	g.scalar(t, `SELECT count(*) FROM game_news WHERE universe_id = $1`, &news)
	if turns != 50 || share != 0.1 || results != 0 || bulletins != 1 || news != 1 {
		t.Errorf("after load: turns %d share %v results %d bulletins %d news %d", turns, share, results, bulletins, news)
	}
	var audits int
	g.scalar(t, `SELECT count(*) FROM audit_log WHERE action = 'game.load' AND detail->>'id' = $1::text`, &audits)
	if audits != 1 {
		t.Errorf("%d audit rows", audits)
	}
	// Nothing held the game after.
	var leases int
	g.scalar(t, `SELECT count(*) FROM universe_turns WHERE universe_id = $1`, &leases)
	if leases != 0 {
		t.Error("the load left the game held")
	}

	// The newer save is still there, and is how the load is undone.
	list, _ := List(ctx, g.st.Pool, g.id, 0, 10)
	if len(list) != 3 || list[0].Seq != 2 || list[0].Current || !list[1].Current || list[1].LoadedAt == nil {
		t.Errorf("list after load: %+v", list)
	}
	after, err := After(ctx, g.st.Pool, g.id, 1)
	if err != nil || len(after) != 1 || after[0].Seq != 2 {
		t.Errorf("after 1: %+v %v", after, err)
	}
	if err := g.st.Load(ctx, g.id, 1, g.owner); !errors.Is(err, ErrCurrent) {
		t.Errorf("loading the current save: %v", err)
	}
	// Play goes on from the load: the next save numbers on from the
	// newest, never reusing seq 2.
	var next int
	g.scalar(t, `SELECT snapshot_seq + 1 FROM universes WHERE id = $1`, &next)
	if next != 3 {
		t.Errorf("next save would be %d", next)
	}
	g.save(t, next, Call, g.player, 45, 0.15)
	if err := g.st.Load(ctx, g.id, 2, g.owner); err != nil {
		t.Fatal(err)
	}
	g.scalar(t, `SELECT turns_left FROM universe_members WHERE universe_id = $1 AND user_id = $2`, &turns, g.player)
	if turns != 20 {
		t.Errorf("back to save 2: turns %d", turns)
	}
	// And back to the very start.
	if err := g.st.Load(ctx, g.id, 0, g.owner); err != nil {
		t.Fatal(err)
	}
	var left *int
	g.scalar(t, `SELECT turns_left FROM universe_members WHERE universe_id = $1 AND user_id = $2`, &left, g.player)
	g.scalar(t, `SELECT count(*) FROM victory_progress WHERE universe_id = $1`, &share)
	if left != nil {
		t.Errorf("the Big Bang's load left turns %v", *left)
	}
}

func TestLoadRefused(t *testing.T) {
	g := newGame(t)
	ctx := context.Background()
	g.save(t, 1, Call, g.player, 50, 0.1)

	// Someone on the game.
	g.exec(t, `INSERT INTO universe_turns (universe_id, user_id, token, expires_at)
		VALUES ($1, $2, gen_random_uuid(), now() + interval '10 minutes')`, g.player)
	if err := g.st.Load(ctx, g.id, 0, g.owner); !errors.Is(err, ErrBusy) {
		t.Errorf("while someone plays: %v", err)
	}
	// A crashed call, its lease expired but not yet salvaged.
	g.exec(t, `UPDATE universe_turns SET expires_at = now() - interval '1 minute' WHERE universe_id = $1`)
	if err := g.st.Load(ctx, g.id, 0, g.owner); !errors.Is(err, ErrBusy) {
		t.Errorf("with a call to salvage: %v", err)
	}
	g.exec(t, `UPDATE universe_turns SET suspended_at = now(), expires_at = now() + interval '10 minutes' WHERE universe_id = $1`)
	if err := g.st.Load(ctx, g.id, 0, g.owner); !errors.Is(err, ErrSuspended) {
		t.Errorf("with a call suspended: %v", err)
	}
	g.exec(t, `DELETE FROM universe_turns WHERE universe_id = $1`)
	// The work after a call (the referee, the replay) still running.
	g.exec(t, `INSERT INTO forward_jobs (universe_id, user_id, state, kind) VALUES ($1, $2, 'running', 'call')`, g.player)
	if err := g.st.Load(ctx, g.id, 0, g.owner); !errors.Is(err, ErrBusy) {
		t.Errorf("while the call's work runs: %v", err)
	}
	// One a restart cut off doesn't count.
	g.exec(t, `UPDATE forward_jobs SET updated_at = now() - interval '2 minutes' WHERE universe_id = $1`)
	if err := g.st.Load(ctx, g.id, 0, g.owner); err != nil {
		t.Errorf("after the job was cut off: %v", err)
	}
	var latest string
	g.scalar(t, `SELECT latest_blob FROM universes WHERE id = $1`, &latest)
	if Seq(latest) != 0 {
		t.Errorf("latest %s", latest)
	}

	// A save made before saves kept state, or one whose blob is gone.
	g.exec(t, `UPDATE universe_snapshots SET state = NULL WHERE universe_id = $1 AND seq = 1`)
	if err := g.st.Load(ctx, g.id, 1, g.owner); !errors.Is(err, ErrNotLoadable) {
		t.Errorf("a save without state: %v", err)
	}
	if err := g.st.Load(ctx, g.id, 5, g.owner); !errors.Is(err, ErrNotFound) {
		t.Errorf("no such save: %v", err)
	}
}

// Judged keeps the referee's progress only while the save is current.
func TestJudgedOnlyWhileCurrent(t *testing.T) {
	g := newGame(t)
	ctx := context.Background()
	one := g.save(t, 1, Call, g.player, 50, 0.1)
	g.save(t, 2, Call, g.player, 40, 0.3)
	g.exec(t, `UPDATE victory_progress SET share = 0.9 WHERE universe_id = $1`)
	if err := Judged(ctx, g.st.Pool, g.id, one); err != nil {
		t.Fatal(err)
	}
	if err := g.st.Load(ctx, g.id, 1, g.owner); err != nil {
		t.Fatal(err)
	}
	var share float64
	g.scalar(t, `SELECT share FROM victory_progress WHERE universe_id = $1 AND user_id = $2`, &share, g.player)
	if share != 0.1 {
		t.Errorf("share %v: a later state was kept with save 1", share)
	}
}
