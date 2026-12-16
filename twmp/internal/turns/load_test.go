package turns

import (
	"context"
	"strings"
	"testing"

	"github.com/mrdon/twvault/twmp/internal/saves"
)

// The owner loads a save and play goes on from it: every call is a
// save with the game's state, loading the Big Bang's starts the game
// over (the trader is gone), the next save takes a fresh number, and
// the undone save can be loaded back.
func TestLoadThenPlay(t *testing.T) {
	svc, key := realService(t)
	ctx := context.Background()
	owner, _ := newPlayer(t, svc.Pool)
	id := newUniverse(t, svc.Pool, key, owner)
	if err := saves.Record(ctx, svc.Pool, saves.Saved{UniverseID: id, Key: key, Kind: saves.Bang}); err != nil {
		t.Fatal(err)
	}
	st := &saves.Store{Pool: svc.Pool, Blobs: svc.Blobs}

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
	shown, turn := call()
	if !strings.Contains(shown, "What Alias") || turn.SavedKey() != SnapshotKey(id, 1) {
		t.Fatalf("first call saved %q", turn.SavedKey())
	}
	one, err := saves.Get(ctx, svc.Pool, id, 1)
	if err != nil || one.Kind != saves.Call || !one.Loadable || !one.Current || one.Day == nil {
		t.Fatalf("the call's save: %+v %v", one, err)
	}
	var turns *int
	if err := svc.Pool.QueryRow(ctx, `SELECT turns_left FROM universe_members WHERE universe_id = $1`, id).Scan(&turns); err != nil || turns == nil {
		t.Fatalf("turns left %v %v", turns, err)
	}
	was := *turns

	if err := st.Load(ctx, id, 0, owner); err != nil {
		t.Fatal(err)
	}
	if err := svc.Pool.QueryRow(ctx, `SELECT turns_left FROM universe_members WHERE universe_id = $1`, id).Scan(&turns); err != nil || turns != nil {
		t.Errorf("after loading the Big Bang, turns left %v %v", turns, err)
	}
	shown, turn = call()
	if !strings.Contains(shown, "What Alias") {
		t.Error("the call after loading the Big Bang found the trader")
	}
	if turn.SavedKey() != SnapshotKey(id, 2) {
		t.Errorf("the call after the load saved %q", turn.SavedKey())
	}
	list, err := saves.List(ctx, svc.Pool, id, 0, 10)
	if err != nil || len(list) != 3 || !list[0].Current || list[1].Seq != 1 || list[2].LoadedAt == nil {
		t.Errorf("saves: %+v %v", list, err)
	}

	// The undone call can be had back.
	if err := st.Load(ctx, id, 1, owner); err != nil {
		t.Fatal(err)
	}
	if err := svc.Pool.QueryRow(ctx, `SELECT turns_left FROM universe_members WHERE universe_id = $1`, id).Scan(&turns); err != nil || turns == nil || *turns != was {
		t.Errorf("back at save 1, turns left %v (was %d) %v", turns, was, err)
	}
	shown, turn = call()
	if strings.Contains(shown, "What Alias") {
		t.Error("back at save 1, the trader is gone")
	}
	if turn.SavedKey() != SnapshotKey(id, 3) {
		t.Errorf("saved %q", turn.SavedKey())
	}
}
