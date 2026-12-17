package turns

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/mrdon/twvault/twmp/internal/blob"
	"github.com/mrdon/twvault/twmp/internal/db/testdb"
	"github.com/mrdon/twvault/twmp/internal/play"
	"github.com/mrdon/twvault/twmp/internal/snapshot"
)

// One holder at a time; an expired lease is taken over, and its old
// holder can then neither refresh nor record a save.
func TestLease(t *testing.T) {
	ctx := context.Background()
	pool := testdb.Open(t)
	a, _ := newPlayer(t, pool)
	b, _ := newPlayer(t, pool)
	id := newUniverse(t, pool, "universes/x/initial.zip", a, b)

	la, err := take(ctx, pool, id, a, time.Minute, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := take(ctx, pool, id, b, time.Minute, 0); !errors.Is(err, ErrBusy) {
		t.Fatalf("second player took a held turn: %v", err)
	}
	if _, err := take(ctx, pool, id, a, time.Minute, 0); !errors.Is(err, ErrBusy) {
		t.Fatalf("the same player took their own held turn again: %v", err)
	}
	if err := la.refresh(ctx, pool, time.Minute); err != nil {
		t.Fatal(err)
	}

	// The holder crashed: its lease runs out and is taken over.
	if _, err := pool.Exec(ctx, `UPDATE universe_turns SET expires_at = now() - interval '1 second'
		WHERE universe_id = $1`, id); err != nil {
		t.Fatal(err)
	}
	lb, err := take(ctx, pool, id, b, time.Minute, 0)
	if err != nil {
		t.Fatalf("expired turn not taken over: %v", err)
	}
	if err := la.refresh(ctx, pool, time.Minute); !errors.Is(err, errLostTurn) {
		t.Errorf("old holder refreshed a lost turn: %v", err)
	}
	if _, err := la.nextSnapshotKey(ctx, pool); !errors.Is(err, errLostTurn) {
		t.Errorf("old holder got a snapshot key: %v", err)
	}
	if err := la.finish(ctx, pool, "universes/x/stale.zip", nil, nil, nil, false, callLog{}, dayRecord{}, nil); !errors.Is(err, errLostTurn) {
		t.Errorf("old holder recorded a save: %v", err)
	}
	if err := la.release(ctx, pool); err != nil {
		t.Fatal(err)
	}

	k1, err := lb.nextSnapshotKey(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	k2, _ := lb.nextSnapshotKey(ctx, pool)
	if k1 == k2 || k1 != SnapshotKey(id, 1) {
		t.Errorf("snapshot keys %q, %q", k1, k2)
	}
	used := 7
	if err := lb.finish(ctx, pool, k2, nil, nil, nil, false, callLog{turnsUsed: &used, helper: "kelvin"}, dayRecord{}, nil); err != nil {
		t.Fatal(err)
	}
	// The call's log row: who, from when the turn was taken, what it used.
	var who, helper string
	var gotUsed int
	var length time.Duration
	if err := pool.QueryRow(ctx, `SELECT user_id::text, turns_used, helper, ended_at - started_at
		FROM universe_turn_log WHERE universe_id = $1`, id).Scan(&who, &gotUsed, &helper, &length); err != nil {
		t.Fatal(err)
	}
	if who != b || gotUsed != 7 || helper != "kelvin" || length < 0 || length > time.Minute {
		t.Errorf("log row: %s used %d via %s, %v long", who, gotUsed, helper, length)
	}
	var latest string
	if err := pool.QueryRow(ctx, `SELECT latest_blob FROM universes WHERE id = $1`, id).Scan(&latest); err != nil {
		t.Fatal(err)
	}
	if latest != k2 {
		t.Errorf("latest %q, want %q", latest, k2)
	}
	// Released with the save: free for the next player.
	lc, err := take(ctx, pool, id, a, time.Minute, 0)
	if err != nil {
		t.Fatalf("turn not free after finishing: %v", err)
	}
	lc.release(ctx, pool)
}

func TestOpenRefused(t *testing.T) {
	ctx := context.Background()
	pool := testdb.Open(t)
	owner, _ := newPlayer(t, pool)
	stranger, _ := newPlayer(t, pool)
	id := newUniverse(t, pool, "universes/x/initial.zip", owner)
	data := t.TempDir()
	svc := &Service{Pool: pool, Blobs: blob.FS{Dir: filepath.Join(data, "blobs")},
		Bases: &snapshot.Bases{Dir: filepath.Join(data, "bases")}, WorkDir: filepath.Join(data, "work")}

	if _, err := svc.Open(ctx, id, stranger); !errors.Is(err, ErrNotMember) {
		t.Errorf("non-member: %v", err)
	}
	if _, err := svc.Open(ctx, "00000000-0000-0000-0000-000000000000", owner); !errors.Is(err, ErrNotFound) {
		t.Errorf("no such game: %v", err)
	}
	if _, err := svc.Open(ctx, "not-a-uuid", owner); !errors.Is(err, ErrNotFound) {
		t.Errorf("bad id: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE universes SET status = 'banging' WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Open(ctx, id, owner); !errors.Is(err, ErrNotReady) {
		t.Errorf("not banged yet: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE universes SET status = 'ready' WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	// The blob is missing: Open fails and gives the turn back.
	if _, err := svc.Open(ctx, id, owner); err == nil {
		t.Fatal("opened a universe with no state blob")
	}
	if l, err := take(ctx, pool, id, owner, time.Minute, 0); err != nil {
		t.Errorf("failed Open kept the turn: %v", err)
	} else {
		l.release(ctx, pool)
	}
}

// The web app sees play's errors, not this package's.
func TestPlayErrors(t *testing.T) {
	pool := testdb.Open(t)
	s := &Service{Pool: pool, WorkDir: t.TempDir()}
	owner, _ := newPlayer(t, pool)
	outsider, _ := newPlayer(t, pool)
	id := newUniverse(t, pool, "universes/x/initial.zip", owner)
	if _, err := s.Play().Open(context.Background(), id, outsider); !errors.Is(err, play.ErrNotMember) {
		t.Fatalf("non-member: %v", err)
	}
}

// A lease reads 'playing' while its call's session runs and 'saving'
// once only the work after it holds the game; a new holder, a resumed
// call and a salvage each set it as what they are.
func TestLeasePhase(t *testing.T) {
	ctx := context.Background()
	pool := testdb.Open(t)
	a, _ := newPlayer(t, pool)
	b, _ := newPlayer(t, pool)
	id := newUniverse(t, pool, "universes/x/initial.zip", a, b)
	phase := func() string {
		t.Helper()
		var p string
		if err := pool.QueryRow(ctx, `SELECT phase FROM universe_turns WHERE universe_id = $1`, id).Scan(&p); err != nil {
			t.Fatal(err)
		}
		return p
	}

	la, err := take(ctx, pool, id, a, time.Minute, 0)
	if err != nil {
		t.Fatal(err)
	}
	if p := phase(); p != "playing" {
		t.Errorf("a new lease is %q", p)
	}
	if err := la.saving(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if p := phase(); p != "saving" {
		t.Errorf("after the session ended: %q", p)
	}

	// A saving holder that crashed: the next player's lease is theirs to play.
	if _, err := pool.Exec(ctx, `UPDATE universe_turns SET expires_at = now() - interval '1 second'
		WHERE universe_id = $1`, id); err != nil {
		t.Fatal(err)
	}
	lb, err := take(ctx, pool, id, b, time.Minute, 0)
	if err != nil {
		t.Fatal(err)
	}
	if p := phase(); p != "playing" {
		t.Errorf("taken over: %q", p)
	}
	// The old holder can't mark its successor's lease.
	if err := la.saving(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if p := phase(); p != "playing" {
		t.Errorf("the old holder marked the new lease: %q", p)
	}

	// Suspended and resumed: its player is back on.
	if err := lb.saving(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if err := lb.suspend(ctx, pool, time.Minute); err != nil {
		t.Fatal(err)
	}
	lr, err := resumeLease(ctx, pool, id, b, time.Minute, 0)
	if err != nil || lr == nil {
		t.Fatalf("resume: %v, %v", lr, err)
	}
	if p := phase(); p != "playing" {
		t.Errorf("resumed: %q", p)
	}

	// Salvaged after its server stopped: nobody is on.
	if _, err := pool.Exec(ctx, `UPDATE universe_turns SET expires_at = now() - interval '1 second'
		WHERE universe_id = $1`, id); err != nil {
		t.Fatal(err)
	}
	svc := &Service{Pool: pool, LeaseTTL: time.Minute}
	if l, _, _, err := svc.claim(ctx, id, lr.token); err != nil || l == nil {
		t.Fatalf("claim: %v, %v", l, err)
	}
	if p := phase(); p != "saving" {
		t.Errorf("salvaging: %q", p)
	}
}
