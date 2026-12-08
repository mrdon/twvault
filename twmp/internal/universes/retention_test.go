package universes_test

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/mrdon/twvault/twmp/internal/blob"
	"github.com/mrdon/twvault/twmp/internal/db/testdb"
	"github.com/mrdon/twvault/twmp/internal/universes"
)

func TestExpireDeletesIdleGames(t *testing.T) {
	ctx := context.Background()
	// Fresh: Expire sweeps the whole database, and another test's service
	// could bang a universe from the shared one into its own blob store.
	s := startService(t, testdb.Fresh(t), fakeBang)
	owner := newUser(t, s)
	spec := func(name string) universes.Spec {
		return universes.Spec{Name: name, Visibility: universes.Invite}
	}
	oldID, err := s.Create(ctx, owner, spec("Old"))
	if err != nil {
		t.Fatal(err)
	}
	newID, err := s.Create(ctx, owner, spec("New"))
	if err != nil {
		t.Fatal(err)
	}
	waitDone(t, s, oldID, 10*time.Second)
	waitDone(t, s, newID, 10*time.Second)
	if _, err := s.Pool.Exec(ctx, `UPDATE universes SET last_active_at = now() - interval '40 days'
		WHERE id = $1`, oldID); err != nil {
		t.Fatal(err)
	}
	// An orphan: files of a universe whose row is already gone.
	orphan := "universes/00000000-0000-0000-0000-000000000000/initial.zip"
	if err := s.Blobs.Put(ctx, orphan, bytes.NewReader([]byte("x"))); err != nil {
		t.Fatal(err)
	}

	n, err := s.Expire(ctx, 30*24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("deleted %d universes, want 1", n)
	}
	if _, err := universes.Get(ctx, s.Pool, oldID, ""); !errors.Is(err, universes.ErrNotFound) {
		t.Errorf("idle universe still there: %v", err)
	}
	for _, key := range []string{universes.InitialKey(oldID), orphan} {
		if _, err := s.Blobs.Get(ctx, key); !errors.Is(err, blob.ErrNotFound) {
			t.Errorf("blob %s still there: %v", key, err)
		}
	}
	if _, err := universes.Get(ctx, s.Pool, newID, ""); err != nil {
		t.Errorf("recent universe deleted: %v", err)
	}
	if r, err := s.Blobs.Get(ctx, universes.InitialKey(newID)); err != nil {
		t.Errorf("recent universe's blob deleted: %v", err)
	} else {
		r.Close()
	}
}

func TestJoinCountsAsActivity(t *testing.T) {
	ctx := context.Background()
	// Fresh: Expire sweeps the whole database, and another test's service
	// could bang a universe from the shared one into its own blob store.
	s := startService(t, testdb.Fresh(t), fakeBang)
	owner, player := newUser(t, s), newUser(t, s)
	id, err := s.Create(ctx, owner, universes.Spec{Name: "Busy", Visibility: universes.Public})
	if err != nil {
		t.Fatal(err)
	}
	waitDone(t, s, id, 10*time.Second)
	if _, err := s.Pool.Exec(ctx, `UPDATE universes SET last_active_at = now() - interval '40 days'
		WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if err := universes.Join(ctx, s.Pool, id, player); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Expire(ctx, 30*24*time.Hour); err != nil {
		t.Fatal(err)
	}
	if _, err := universes.Get(ctx, s.Pool, id, ""); err != nil {
		t.Errorf("universe someone just joined was deleted: %v", err)
	}
}

func TestGameLimits(t *testing.T) {
	ctx := context.Background()
	// Fresh: the server-wide cap counts every game in the database.
	s := startService(t, testdb.Fresh(t), fakeBang)
	s.Limits = func(context.Context) (universes.Limits, error) {
		return universes.Limits{MaxPerUser: 2, MaxTotal: 3}, nil
	}
	a, b := newUser(t, s), newUser(t, s)
	spec := universes.Spec{Name: "Capped", Visibility: universes.Invite}
	for i := 0; i < 2; i++ {
		if _, err := s.Create(ctx, a, spec); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Create(ctx, a, spec); !errors.Is(err, universes.ErrTooMany) {
		t.Fatalf("third game for one user: %v", err)
	}
	if _, err := s.Create(ctx, b, spec); err != nil {
		t.Fatalf("another user blocked by the first's limit: %v", err)
	}
	if _, err := s.Create(ctx, b, spec); !errors.Is(err, universes.ErrFull) {
		t.Fatalf("game past the server cap: %v", err)
	}
}
