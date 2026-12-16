package turns

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mrdon/twvault/internal/game"
	"github.com/mrdon/twvault/twmp/internal/saves"
	"github.com/mrdon/twvault/twmp/internal/snapshot"
	"github.com/mrdon/twvault/twmp/internal/universes"
)

// The owner loads a save and play goes on from it, as it was: every
// call is a save with the game's state; loading one saved days ago
// puts the game back on the save's date, so the next call runs no
// nights and plays the same day; the copy takes a fresh number; and
// loading the Big Bang starts the game over.
func TestLoadThenPlay(t *testing.T) {
	svc, key := realService(t)
	ctx := context.Background()
	owner, _ := newPlayer(t, svc.Pool)
	id := newUniverse(t, svc.Pool, key, owner)
	if err := saves.Record(ctx, svc.Pool, saves.Saved{UniverseID: id, Key: key, Kind: saves.Bang}); err != nil {
		t.Fatal(err)
	}
	call := func() (shown string, turn *Turn) {
		t.Helper()
		turn, err := svc.OpenTurn(ctx, id, owner)
		if err != nil {
			t.Fatal(err)
		}
		scr := watchScreen(turn)
		shown = playToCommand(t, scr, turn)
		endTurn(t, scr, turn)
		return shown, turn
	}
	turnsLeft := func() *int {
		t.Helper()
		var n *int
		if err := svc.Pool.QueryRow(ctx, `SELECT turns_left FROM universe_members WHERE universe_id = $1`, id).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	shown, turn := call()
	if !strings.Contains(shown, "What Alias") || turn.SavedKey() != SnapshotKey(id, 1) {
		t.Fatalf("first call saved %q", turn.SavedKey())
	}
	one, err := saves.Get(ctx, svc.Pool, id, 1)
	if err != nil || one.Kind != saves.Call || !one.Loadable || !one.Current || one.Day == nil {
		t.Fatalf("the call's save: %+v %v", one, err)
	}
	was := turnsLeft()
	if was == nil {
		t.Fatal("no turns left recorded")
	}
	day := gameNow(t, svc, SnapshotKey(id, 1))
	call() // save 2

	// Three days pass after save 1: its game, restored now, would read
	// three days on and run three nights. (The save's own files are
	// left as they are; only its calendar and time are moved.)
	dir := restored(t, svc, SnapshotKey(id, 1))
	if err := game.SetEraBack(dir, -3); err != nil {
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
	aged := "universes/" + id + "/aged-1.zip"
	if err := svc.Blobs.Put(ctx, aged, bytes.NewReader(data)); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Pool.Exec(ctx, `UPDATE universe_snapshots SET blob_key = $2, saved_at = saved_at - interval '3 days'
		WHERE universe_id = $1 AND seq = 1`, id, aged); err != nil {
		t.Fatal(err)
	}
	if got := game.GameNow(restored(t, svc, aged)); calendarDate(got) != calendarDate(day).AddDate(0, 0, 3) {
		t.Fatalf("aged save reads %v, want three days after %v", got, day)
	}

	if err := svc.LoadSave(ctx, id, 1, owner); err != nil {
		t.Fatal(err)
	}
	cur, err := saves.List(ctx, svc.Pool, id, 0, 1)
	if err != nil || len(cur) != 1 || cur[0].Key != SnapshotKey(id, 3) || cur[0].From == nil || *cur[0].From != 1 {
		t.Fatalf("current after the load: %+v %v", cur, err)
	}
	if got := gameNow(t, svc, cur[0].Key); calendarDate(got) != calendarDate(day) {
		t.Errorf("the loaded game reads %v, want the save's %v", got, day)
	}
	if n := turnsLeft(); n == nil || *n != *was {
		t.Errorf("turns left after the load %v, want %d", n, *was)
	}
	if m, _ := filepath.Glob(filepath.Join(svc.WorkDir, id, "*")); len(m) != 0 {
		t.Errorf("the load left %q", m)
	}
	shown, turn = call()
	if strings.Contains(shown, "What Alias") {
		t.Error("back at save 1, the trader is gone")
	}
	if turn.Nights() != 0 {
		t.Errorf("the call after the load ran %d nights", turn.Nights())
	}
	if turn.SavedKey() != SnapshotKey(id, 4) {
		t.Errorf("the call after the load saved %q", turn.SavedKey())
	}
	if s, err := saves.Get(ctx, svc.Pool, id, 4); err != nil || s.Day == nil || !s.Day.Equal(calendarDate(day)) {
		t.Errorf("the call after the load played %+v, want the save's day %v (%v)", s.Day, day, err)
	}
	if n := turnsLeft(); n == nil || *n != *was {
		t.Errorf("turns left after the next call %v, want %d", n, *was)
	}

	// Back to the very start: the trader is gone.
	if err := svc.LoadSave(ctx, id, 0, owner); err != nil {
		t.Fatal(err)
	}
	if n := turnsLeft(); n != nil {
		t.Errorf("after loading the Big Bang, turns left %v", *n)
	}
	shown, _ = call()
	if !strings.Contains(shown, "What Alias") {
		t.Error("the call after loading the Big Bang found the trader")
	}
	if _, err := os.Stat(filepath.Join(svc.WorkDir, id)); err == nil {
		if m, _ := filepath.Glob(filepath.Join(svc.WorkDir, id, "forward-*")); len(m) != 0 {
			t.Errorf("a load's folder was left: %q", m)
		}
	}
}
