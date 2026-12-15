package turns

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/game"
	"github.com/mrdon/twvault/twmp/internal/db/testdb"
	"github.com/mrdon/twvault/twmp/internal/snapshot"
	"github.com/mrdon/twvault/twmp/internal/universes"
)

// A server that dies mid-call leaves the call's game in its working
// directory; the next server saves it as the call's end would have: the
// game as the player left it, the nights it ran not run again, the turns
// they had left. While the lease is still live (another server's call),
// the leftover is left alone.
func TestSalvageCrashedCall(t *testing.T) {
	svc, key := realService(t)
	ctx := context.Background()
	owner, handle := newPlayer(t, svc.Pool)
	id := newUniverse(t, svc.Pool, staleKey(t, svc, key, 3), owner)

	turn, err := svc.OpenTurn(ctx, id, owner)
	if err != nil {
		t.Fatal(err)
	}
	scr := watchScreen(turn)
	playToCommand(t, scr, turn)
	if turn.Nights() != 3 {
		t.Fatalf("ran %d nights, want 3", turn.Nights())
	}
	var live int
	select {
	case live = <-turn.TurnsLeft():
	case <-time.After(30 * time.Second):
		t.Fatal("no turns left during the call")
	}
	dir := turn.gs.GameDir
	waitState(t, dir, func(c callState) bool { return c.CaughtUp && c.TurnsKnown && c.TurnsLeft == live })

	// The crash: the next server finds the call's files as they were.
	work2 := filepath.Join(t.TempDir(), "work")
	crashCopy(t, svc.WorkDir, work2, id)
	svc2 := &Service{Pool: svc.Pool, Blobs: svc.Blobs, Bases: svc.Bases, WorkDir: work2}
	if err := svc2.CleanWorkDir(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(work2, id, filepath.Base(dir))); err != nil {
		t.Fatalf("a live call's directory was not kept: %v", err)
	}

	// The first server is gone: its lease expires.
	if _, err := svc.Pool.Exec(ctx, `UPDATE universe_turns SET expires_at = now() WHERE universe_id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if err := svc2.CleanWorkDir(ctx); err != nil {
		t.Fatal(err)
	}
	if m, _ := filepath.Glob(filepath.Join(work2, "*", "*")); len(m) != 0 {
		t.Errorf("left behind: %q", m)
	}
	var latest string
	var stored *int
	if err := svc.Pool.QueryRow(ctx, `SELECT u.latest_blob, m.turns_left FROM universes u
		JOIN universe_members m ON m.universe_id = u.id AND m.user_id = $2 WHERE u.id = $1`, id, owner).
		Scan(&latest, &stored); err != nil {
		t.Fatal(err)
	}
	if latest != SnapshotKey(id, 1) {
		t.Fatalf("latest state %q", latest)
	}
	if stored == nil || *stored != live {
		t.Errorf("turns left stored %v, want %d", stored, live)
	}
	saved := restored(t, svc, latest)
	if !bytes.Contains(twdata(t, saved), []byte(handle)) {
		t.Error("the salvaged game has no trader for the player")
	}
	var calls int
	if err := svc.Pool.QueryRow(ctx, `SELECT count(*) FROM universe_turn_log WHERE universe_id = $1`, id).Scan(&calls); err != nil || calls != 1 {
		t.Errorf("%d calls logged (%v)", calls, err)
	}

	// The crashed server's call can't save over it.
	turn.Hangup()
	if err := waitTurn(t, turn, nil); !errors.Is(err, errLostTurn) {
		t.Errorf("the lost call's end: %v", err)
	}

	// The next call starts from the salvaged game: no nights run again,
	// no new trader asked for.
	turn2, err := svc2.OpenTurn(ctx, id, owner)
	if err != nil {
		t.Fatal(err)
	}
	scr2 := watchScreen(turn2)
	if shown := playToCommand(t, scr2, turn2); strings.Contains(shown, "What Alias") {
		t.Error("the next call asked for a new trader")
	}
	if turn2.Nights() != 0 {
		t.Errorf("the next call ran %d nights again", turn2.Nights())
	}
	endTurn(t, scr2, turn2)
}

// A leftover whose lease was taken over (the call's game went on from
// its last save) is removed, not saved over the newer state.
func TestSalvageTakenOver(t *testing.T) {
	svc, key := realService(t)
	ctx := context.Background()
	owner, _ := newPlayer(t, svc.Pool)
	id := newUniverse(t, svc.Pool, key, owner)
	turn, err := svc.OpenTurn(ctx, id, owner)
	if err != nil {
		t.Fatal(err)
	}
	scr := watchScreen(turn)
	playToCommand(t, scr, turn)
	waitState(t, turn.gs.GameDir, func(c callState) bool { return c.CaughtUp })
	work2 := filepath.Join(t.TempDir(), "work")
	crashCopy(t, svc.WorkDir, work2, id)
	endTurn(t, scr, turn) // the lease ends; a later call may take another
	l, err := take(ctx, svc.Pool, id, owner, time.Minute, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer l.release(ctx, svc.Pool)

	svc2 := &Service{Pool: svc.Pool, Blobs: svc.Blobs, Bases: svc.Bases, WorkDir: work2}
	if err := svc2.CleanWorkDir(ctx); err != nil {
		t.Fatal(err)
	}
	if m, _ := filepath.Glob(filepath.Join(work2, "*", "*")); len(m) != 0 {
		t.Errorf("left behind: %q", m)
	}
	var latest string
	if err := svc.Pool.QueryRow(ctx, `SELECT latest_blob FROM universes WHERE id = $1`, id).Scan(&latest); err != nil {
		t.Fatal(err)
	}
	if latest != turn.SavedKey() {
		t.Errorf("latest state %q, want the clean end's %q", latest, turn.SavedKey())
	}
}

// staleKey stores the state at key as last maintained days ago.
func staleKey(t *testing.T, svc *Service, key string, days int) string {
	t.Helper()
	ctx := context.Background()
	dir := restored(t, svc, key)
	ago := game.GameNow(dir).AddDate(0, 0, -days).Format("2006-01-02")
	if err := os.WriteFile(filepath.Join(dir, ".tw-maintenance"), []byte(ago+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	base, err := svc.Bases.Ensure(ctx, universes.Version)
	if err != nil {
		t.Fatal(err)
	}
	data, err := snapshot.Pack(dir, base)
	if err != nil {
		t.Fatal(err)
	}
	old := "universes/test-" + testdb.Unique() + "/old.zip"
	if err := svc.Blobs.Put(ctx, old, bytes.NewReader(data)); err != nil {
		t.Fatal(err)
	}
	return old
}

// waitState waits for the call's state file to satisfy ok.
func waitState(t *testing.T, dir string, ok func(callState) bool) {
	t.Helper()
	for range 300 {
		if c, err := readCallState(dir); err == nil && ok(c) {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	c, err := readCallState(dir)
	t.Fatalf("call state %+v (%v)", c, err)
}

// crashCopy copies a universe's working folder as a crash would leave
// it: the game's files and the call's state, as they are now.
func crashCopy(t *testing.T, from, to, universeID string) {
	t.Helper()
	if err := os.CopyFS(filepath.Join(to, universeID), os.DirFS(filepath.Join(from, universeID))); err != nil {
		t.Fatal(err)
	}
}
