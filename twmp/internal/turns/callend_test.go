package turns

import (
	"context"
	"io"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/mrdon/twvault/twmp/internal/play"
)

// reportingRivals has rivals due and plays one, reporting it as the
// real hook does, with something to save.
type reportingRivals struct{}

func (reportingRivals) Due(context.Context, string) (bool, error) { return true, nil }

func (reportingRivals) Play(_ context.Context, s RivalSlice) (RivalSave, error) {
	if s.Report == nil {
		return nil, nil
	}
	s.Report(play.ForwardStep{Kind: play.StepRival, Rival: "Krell", Owed: 10})
	s.Report(play.ForwardStep{Kind: play.StepRival, Rival: "Krell", Owed: 10, Used: 10, Done: true})
	return func(context.Context, pgx.Tx) error { return nil }, nil
}

// The work after a call is told to CallEnd, step by step, ending once:
// the game's save, the rivals, their save, the replay.
func TestCallEndSteps(t *testing.T) {
	svc, key := realService(t)
	owner, _ := newPlayer(t, svc.Pool)
	id := newUniverse(t, svc.Pool, key, owner)
	svc.Rivals = reportingRivals{}
	var mu sync.Mutex
	var steps []string
	ends := 0
	svc.CallEnd = func(universeID, userID string) (func(play.ForwardStep), func(error)) {
		if universeID != id || userID != owner {
			t.Errorf("CallEnd for %s %s", universeID, userID)
		}
		return func(s play.ForwardStep) {
				mu.Lock()
				defer mu.Unlock()
				steps = append(steps, s.Kind)
			}, func(err error) {
				mu.Lock()
				defer mu.Unlock()
				if err != nil {
					t.Errorf("ended: %v", err)
				}
				ends++
			}
	}
	turn, err := svc.OpenTurn(context.Background(), id, owner)
	if err != nil {
		t.Fatal(err)
	}
	go io.Copy(io.Discard, turn)
	turn.Hangup()
	if err := waitTurn(t, turn, nil); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	want := []string{play.StepSaveGame, play.StepRival, play.StepRival, play.StepSaveRivals, play.StepReplay}
	if !slices.Equal(steps, want) || ends != 1 {
		t.Errorf("steps %s, ended %d times; want %s, once", strings.Join(steps, " "), ends, strings.Join(want, " "))
	}
}
