package turns

import (
	"context"
	"io"
	"testing"
	"time"
)

// fakeRivals is a Rivals hook that has rivals due or not, and counts
// its slices.
type fakeRivals struct {
	due    bool
	played int
}

func (f *fakeRivals) Due(context.Context, string) (bool, error) { return f.due, nil }

func (f *fakeRivals) Play(context.Context, RivalSlice) (RivalSave, error) {
	f.played++
	return nil, nil
}

// heldAtLook is a Referee that notes, when it looks after the player's
// save, whether the turn is still held.
type heldAtLook struct {
	t    *testing.T
	svc  *Service
	held []bool
}

func (r *heldAtLook) Look(_, universeID, _ string, _ time.Time) Judgement {
	var n int
	if err := r.svc.Pool.QueryRow(context.Background(), `SELECT count(*) FROM universe_turns WHERE universe_id = $1`,
		universeID).Scan(&n); err != nil {
		r.t.Fatal(err)
	}
	r.held = append(r.held, n > 0)
	return nil
}

// A game with no rivals due releases the turn with the player's save,
// as before rivals; only one with rivals keeps it for them.
func TestTurnKeptOnlyForRivals(t *testing.T) {
	svc, key := realService(t)
	owner, _ := newPlayer(t, svc.Pool)
	id := newUniverse(t, svc.Pool, key, owner)
	ref := &heldAtLook{t: t, svc: svc}
	hook := &fakeRivals{}
	svc.Referee, svc.Rivals = ref, hook
	for _, due := range []bool{false, true} {
		hook.due, ref.held = due, nil
		turn, err := svc.OpenTurn(context.Background(), id, owner)
		if err != nil {
			t.Fatal(err)
		}
		go io.Copy(io.Discard, turn)
		turn.Hangup()
		if err := turn.Wait(); err != nil {
			t.Fatal(err)
		}
		if len(ref.held) == 0 || ref.held[0] != due {
			t.Errorf("rivals due %v: held after the save %v", due, ref.held)
		}
	}
	if hook.played != 1 {
		t.Errorf("rivals played %d times, want once (only when due)", hook.played)
	}
	var n int
	if err := svc.Pool.QueryRow(context.Background(), `SELECT count(*) FROM universe_turns WHERE universe_id = $1`,
		id).Scan(&n); err != nil || n != 0 {
		t.Errorf("turn still held at the end: %d %v", n, err)
	}
}
