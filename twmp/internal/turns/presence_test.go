package turns

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/mrdon/twvault/twmp/internal/db/testdb"
)

// A turn held by a running server stays held; once that server is gone
// (its lock's connection closed, as in a crash), a sweep frees it for
// anyone at once, long before its lease would run out.
func TestPresenceFreesACrashedServersTurn(t *testing.T) {
	ctx := context.Background()
	pool := testdb.Open(t)
	a, _ := newPlayer(t, pool)
	id := newUniverse(t, pool, "universes/x/initial.zip", a)

	crashCtx, crash := context.WithCancel(ctx)
	defer crash()
	gone, err := StartPresence(crashCtx, pool, nil)
	if err != nil {
		t.Fatal(err)
	}
	var freed []string
	here, err := StartPresence(ctx, pool, func(u, _ string) { freed = append(freed, u) })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = here.conn.Close(ctx) })

	if _, err := take(ctx, pool, id, a, time.Hour, gone.ID()); err != nil {
		t.Fatal(err)
	}
	if err := here.sweep(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := take(ctx, pool, id, a, time.Hour, here.ID()); !errors.Is(err, ErrBusy) {
		t.Fatalf("took a turn its live server holds: %v", err)
	}

	// The server dies: its connection, and so its lock, goes.
	if err := gone.conn.Close(ctx); err != nil {
		t.Fatal(err)
	}
	if err := here.sweep(ctx); err != nil {
		t.Fatal(err)
	}
	if len(freed) != 1 || freed[0] != id {
		t.Errorf("freed %v, want [%s]", freed, id)
	}
	l, err := take(ctx, pool, id, a, time.Hour, here.ID())
	if err != nil {
		t.Fatalf("crashed server's turn not freed: %v", err)
	}

	// The new holder is alive: sweeping leaves it alone.
	if err := here.sweep(ctx); err != nil {
		t.Fatal(err)
	}
	if err := l.refresh(ctx, pool, time.Hour); err != nil {
		t.Errorf("live turn swept: %v", err)
	}
}
