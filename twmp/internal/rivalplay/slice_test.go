package rivalplay

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mrdon/twvault/internal/tw103d/census"
	"github.com/mrdon/twvault/internal/tw103d/fixes"
	"github.com/mrdon/twvault/internal/tw103d/rolling"
	"github.com/mrdon/twvault/twmp/internal/blob"
	"github.com/mrdon/twvault/twmp/internal/db/testdb"
	"github.com/mrdon/twvault/twmp/internal/rivals"
	"github.com/mrdon/twvault/twmp/internal/sitecfg"
	"github.com/mrdon/twvault/twmp/internal/snapshot"
	"github.com/mrdon/twvault/twmp/internal/turns"
	"github.com/mrdon/twvault/twmp/internal/universes"
	"github.com/mrdon/twvault/twmp/internal/users"
)

// bang is one real registered Big Bang the tests share.
var bang struct {
	once  sync.Once
	dir   string
	data  []byte
	err   error
	store blob.FS
	bases *snapshot.Bases
}

// rivalGame makes a ready game from the shared Big Bang (patched for
// rolling turns if rolling), with an owner and the rivals given as
// name/preset pairs, and a turns service with the hook.
func rivalGame(t *testing.T, rolling bool, pairs ...string) (svc *turns.Service, id, owner string) {
	t.Helper()
	if testing.Short() {
		t.Skip("runs TradeWars on the emulator")
	}
	if !universes.Registered() {
		t.Skip("rivals play registered 1.03d: set TW_1X_KEY")
	}
	pool := testdb.Open(t)
	ctx := context.Background()
	bang.once.Do(func() {
		if bang.dir, bang.err = os.MkdirTemp("", "twmp-rivals"); bang.err != nil {
			return
		}
		bang.store = blob.FS{Dir: filepath.Join(bang.dir, "blobs")}
		bang.bases = &snapshot.Bases{Dir: filepath.Join(bang.dir, "bases"), Blobs: bang.store}
		bang.data, bang.err = universes.Bang(ctx, bang.bases, filepath.Join(bang.dir, "bang"), universes.Edits{},
			func(string) {})
	})
	if bang.err != nil {
		t.Fatal(bang.err)
	}
	data := bang.data
	if rolling {
		dir := restore(t, bang.store, bang.bases, putBlob(t, data))
		if err := fixes.Apply(dir, []string{fixes.RollingTurns}); err != nil {
			t.Fatal(err)
		}
		base, err := bang.bases.Ensure(ctx, universes.Version)
		if err != nil {
			t.Fatal(err)
		}
		if data, err = snapshot.Pack(dir, base); err != nil {
			t.Fatal(err)
		}
	}
	key := putBlob(t, data)
	owner = newOwner(t, pool)
	mode := universes.TurnsClassic
	if rolling {
		mode = universes.TurnsRolling
	}
	if err := pool.QueryRow(ctx, `INSERT INTO universes (name, owner_id, created_by, status, initial_blob, turn_mode)
		VALUES ('Rivals test', $1, $1, 'ready', $2, $3) RETURNING id::text`, owner, key, mode).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO universe_members (universe_id, user_id, role) VALUES ($1, $2, 'owner')`,
		id, owner); err != nil {
		t.Fatal(err)
	}
	for i := 0; i+1 < len(pairs); i += 2 {
		if _, err := pool.Exec(ctx, `INSERT INTO universe_rivals (universe_id, slot, name, preset) VALUES ($1, $2, $3, $4)`,
			id, i/2, pairs[i], pairs[i+1]); err != nil {
			t.Fatal(err)
		}
	}
	svc = &turns.Service{Pool: pool, Blobs: bang.store, Bases: bang.bases, WorkDir: filepath.Join(t.TempDir(), "work"),
		Rivals: &Hook{Pool: pool, Settings: &sitecfg.Store{DB: pool,
			Env: map[string]int{sitecfg.RivalTurns: 20, sitecfg.RivalSliceSeconds: 60}}}}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		svc.Shutdown(ctx)
	})
	return svc, id, owner
}

func putBlob(t *testing.T, data []byte) string {
	t.Helper()
	key := "universes/rivals-" + testdb.Unique() + "/initial.zip"
	if err := bang.store.Put(context.Background(), key, bytes.NewReader(data)); err != nil {
		t.Fatal(err)
	}
	return key
}

// A player's turn is saved, then two rivals play their slice in the same
// held turn: the snapshot after it holds their traders and memories,
// and the turn is free again. A rival that fails loses only the slice.
func TestRivalsPlayAfterATurn(t *testing.T) {
	names := []string{"Krell Varn", "Madame Oro"}
	svc, id, owner := rivalGame(t, false, names[0], "merchant", names[1], "baron")
	pool, store, bases := svc.Pool, bang.store, bang.bases
	ctx := context.Background()

	var slice time.Duration
	playDay = func(ctx context.Context, d rivals.Day) (rivals.Report, error) {
		rep, err := rivals.PlayDay(ctx, d)
		slice += rep.Wall
		t.Logf("%s: %d turns, %s, %v (wall %v, %s CPU)", d.Name, rep.TurnsUsed, rep.Stopped, err, rep.Wall, rep.CPU)
		return rep, err
	}
	t.Cleanup(func() { playDay = rivals.PlayDay })

	// A call that hangs up at once is still a saved turn.
	turn := hangUp(t, svc, id, owner)
	t.Logf("the rivals' days took %v", slice)
	if turn.SavedKey() == "" || turn.RivalsKey() == "" || turn.RivalsKey() == turn.SavedKey() {
		t.Fatalf("saved %q, rivals %q", turn.SavedKey(), turn.RivalsKey())
	}
	if latest(t, pool, id) != turn.RivalsKey() {
		t.Errorf("latest is %q, not the rivals' snapshot", latest(t, pool, id))
	}
	free(t, pool, id)
	game := restore(t, store, bases, turn.RivalsKey())
	c, err := census.Read(game)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range names {
		if _, ok := c.Player(n); !ok {
			t.Errorf("no trader %s after the slice", n)
		}
		if _, err := os.Stat(rivals.MemoryPath(game, n)); err != nil {
			t.Errorf("%s's memory isn't in the snapshot: %v", n, err)
		}
	}
	var cursor int
	if err := pool.QueryRow(ctx, `SELECT rival_cursor FROM universes WHERE id = $1`, id).Scan(&cursor); err != nil {
		t.Fatal(err)
	}
	if cursor == 0 {
		t.Error("the order didn't turn")
	}

	// Rivals that fail: the player's turn stands, each one's error is
	// kept, and the turn is released.
	playDay = func(context.Context, rivals.Day) (rivals.Report, error) {
		return rivals.Report{}, errors.New("a rival's bad day")
	}
	turn = hangUp(t, svc, id, owner)
	if turn.SavedKey() == "" {
		t.Errorf("after a failed slice: saved %q", turn.SavedKey())
	}
	var failed int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM universe_rivals WHERE universe_id = $1 AND last_error IS NOT NULL`,
		id).Scan(&failed); err != nil {
		t.Fatal(err)
	}
	if failed != len(names) {
		t.Errorf("%d rivals' errors kept, want %d", failed, len(names))
	}
	free(t, pool, id)
}

func newOwner(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	ctx := context.Background()
	u, err := users.Create(ctx, pool, "rivals-"+testdb.Unique()+"@example.com", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := users.SetHandle(ctx, pool, u.ID, "P"+testdb.Unique()); err != nil {
		t.Fatal(err)
	}
	return u.ID
}

// hangUp opens a turn, hangs up at once and waits for it to be over,
// rivals and all.
func hangUp(t *testing.T, svc *turns.Service, id, user string) *turns.Turn {
	t.Helper()
	turn, err := svc.OpenTurn(context.Background(), id, user)
	if err != nil {
		t.Fatal(err)
	}
	go io.Copy(io.Discard, turn)
	start := time.Now()
	turn.Hangup()
	if err := turn.Wait(); err != nil {
		t.Fatal(err)
	}
	t.Logf("hang-up to free, rivals included: %v", time.Since(start))
	return turn
}

func latest(t *testing.T, pool *pgxpool.Pool, id string) string {
	t.Helper()
	var k string
	if err := pool.QueryRow(context.Background(), `SELECT coalesce(latest_blob, '') FROM universes WHERE id = $1`,
		id).Scan(&k); err != nil {
		t.Fatal(err)
	}
	return k
}

// free fails the test if the turn is still held.
func free(t *testing.T, pool *pgxpool.Pool, id string) {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM universe_turns WHERE universe_id = $1`,
		id).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Error("the turn is still held")
	}
}

func restore(t *testing.T, store blob.Store, bases *snapshot.Bases, key string) string {
	t.Helper()
	r, err := store.Get(context.Background(), key)
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(r)
	r.Close()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "game")
	if err := snapshot.Restore(context.Background(), bases, data, dir); err != nil {
		t.Fatal(err)
	}
	return dir
}

// In a rolling game a rival's first run makes its trader with the
// game's own day of turns; after that each run adds its ship's share of
// the hours since the last to what it held, as a player's grant does.
func TestRollingRivalBanksLikeAPlayer(t *testing.T) {
	svc, id, owner := rivalGame(t, true, "Krell Varn", "merchant")
	ctx := context.Background()
	lastRun := func() *time.Time {
		t.Helper()
		var at *time.Time
		if err := svc.Pool.QueryRow(ctx, `SELECT last_run_at FROM universe_rivals WHERE universe_id = $1 AND slot = 0`,
			id).Scan(&at); err != nil {
			t.Fatal(err)
		}
		return at
	}
	// After a turn a rival plays the rest of its day: what it played
	// is what it was given; held is what it logged in with.
	var used, held int
	playDay = func(ctx context.Context, d rivals.Day) (rivals.Report, error) {
		if _, err := rolling.Update(d.GameDir, d.Name, func(tr rolling.Trader) int { held = tr.Turns; return held }); err != nil {
			t.Error(err)
		}
		rep, err := rivals.PlayDay(ctx, d)
		used = rep.TurnsUsed
		return rep, err
	}
	t.Cleanup(func() { playDay = rivals.PlayDay })
	turn := hangUp(t, svc, id, owner)
	if turn.RivalsKey() == "" || lastRun() == nil {
		t.Fatalf("first run: snapshot %q, clock %v", turn.RivalsKey(), lastRun())
	}
	// A new trader's day (60 at BIGBANG's defaults): the game gave it,
	// not twmp.
	first := used
	if first < 30 {
		t.Fatalf("a new rival played %d turns: it never got the game's day", first)
	}

	// Three hours later: 2.5 an hour for a Merchant Cruiser at 60 a day
	// is 7 turns, which replace the rest of its first day.
	if _, err := svc.Pool.Exec(ctx, `UPDATE universe_rivals SET last_run_at = now() - interval '3 hours 10 minutes'
		WHERE universe_id = $1`, id); err != nil {
		t.Fatal(err)
	}
	before := *lastRun()
	// Added to what it kept back from its first day.
	kept := 60 - first
	used = 0
	hangUp(t, svc, id, owner)
	if held != kept+7 {
		t.Errorf("after 3 hours the rival logged in with %d turns, want the %d it kept and the 7 granted", held, kept)
	}
	// The clock moves by what the 7 turns are worth at 2.5 an hour, as a
	// player's (turns.RollingGrant): the rest of the hour carries on.
	if moved := lastRun().Sub(before); moved != 2*time.Hour+48*time.Minute {
		t.Errorf("the clock moved %v, want the 2h48m the 7 turns are worth", moved)
	}
}

// A rival that fails every time can't keep the others from playing:
// its error is kept and the others play on in the same slice and are
// saved; it sits out the next slices, and when tried again it goes
// last.
func TestFailingRivalDoesNotBlock(t *testing.T) {
	svc, id, owner := rivalGame(t, false, "Krell Varn", "merchant", "Madame Oro", "baron")
	ctx := context.Background()
	var calls []string
	playDay = func(ctx context.Context, d rivals.Day) (rivals.Report, error) {
		calls = append(calls, d.Name)
		if d.Name == "Krell Varn" {
			return rivals.Report{}, errors.New("Krell's bad day")
		}
		return rivals.PlayDay(ctx, d)
	}
	t.Cleanup(func() { playDay = rivals.PlayDay })
	lastError := func() (msg *string) {
		t.Helper()
		if err := svc.Pool.QueryRow(ctx, `SELECT last_error FROM universe_rivals WHERE universe_id = $1 AND slot = 0`,
			id).Scan(&msg); err != nil {
			t.Fatal(err)
		}
		return msg
	}

	// The cursor starts at 0: Krell goes first and fails; Oro plays on.
	turn := hangUp(t, svc, id, owner)
	if !slices.Equal(calls, []string{"Krell Varn", "Madame Oro"}) || turn.RivalsKey() == "" ||
		latest(t, svc.Pool, id) != turn.RivalsKey() {
		t.Fatalf("first slice: played %v, saved %q", calls, turn.RivalsKey())
	}
	if m := lastError(); m == nil || !strings.Contains(*m, "bad day") {
		t.Errorf("Krell's error wasn't kept: %v", m)
	}
	free(t, svc.Pool, id)

	// Next: Krell sits out, Oro plays and is saved.
	calls = nil
	turn = hangUp(t, svc, id, owner)
	if !slices.Equal(calls, []string{"Madame Oro"}) || turn.RivalsKey() == "" ||
		latest(t, svc.Pool, id) != turn.RivalsKey() {
		t.Fatalf("second slice: played %v, saved %q", calls, turn.RivalsKey())
	}
	c, err := census.Read(restore(t, bang.store, bang.bases, turn.RivalsKey()))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := c.Player("Madame Oro"); !ok {
		t.Error("Oro's trader isn't in the snapshot")
	}
	free(t, svc.Pool, id)

	// Its bench over, Krell is tried again, after Oro.
	if _, err := svc.Pool.Exec(ctx, `UPDATE universe_rivals SET last_error_at = now() - interval '7 hours'
		WHERE universe_id = $1 AND slot = 0`, id); err != nil {
		t.Fatal(err)
	}
	calls = nil
	hangUp(t, svc, id, owner)
	if !slices.Equal(calls, []string{"Madame Oro", "Krell Varn"}) {
		t.Errorf("after the bench: played %v, want Oro then Krell", calls)
	}
	free(t, svc.Pool, id)
}

// A fast forward gives a rolling game's rival the day that passed (a
// Merchant Cruiser's 60 at BIGBANG's defaults), added to what it kept
// back, not one slice of it, however recently it ran.
func TestRollingRivalFastForward(t *testing.T) {
	svc, id, owner := rivalGame(t, true, "Krell Varn", "merchant")
	ctx := context.Background()
	// It makes its trader with the game's day (60 at BIGBANG's
	// defaults) and keeps what it doesn't play.
	var used int
	playDay = func(ctx context.Context, d rivals.Day) (rivals.Report, error) {
		rep, err := rivals.PlayDay(ctx, d)
		used = rep.TurnsUsed
		return rep, err
	}
	hangUp(t, svc, id, owner)
	kept := 60 - used
	var held, limit int
	playDay = func(ctx context.Context, d rivals.Day) (rivals.Report, error) {
		limit = d.MaxTurns
		if _, err := rolling.Update(d.GameDir, d.Name, func(tr rolling.Trader) int { held = tr.Turns; return held }); err != nil {
			t.Error(err)
		}
		return rivals.PlayDay(ctx, d)
	}
	t.Cleanup(func() { playDay = rivals.PlayDay })
	// The host's date, not the database's current_date: the game's day
	// is the host's, and the database may be on UTC past midnight.
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	if _, err := svc.Pool.Exec(ctx, `UPDATE universe_members SET out_day = $2 WHERE universe_id = $1`,
		id, today); err != nil {
		t.Fatal(err)
	}
	if err := svc.FastForward(ctx, id, owner, nil); err != nil {
		t.Fatal(err)
	}
	if held != kept+60 || limit != rolling.MaxTurns {
		t.Errorf("the rival started its day with %d turns, limit %d; want the %d it kept and 60, no slice limit", held, limit, kept)
	}
}
