package rivalplay

import (
	"bytes"
	"context"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mrdon/twvault/twmp/internal/rivals"
	"github.com/mrdon/twvault/twmp/internal/universes"
)

// A game's rivals don't cloak unless its creator lets them: the
// setting reaches each rival's day.
func TestRivalCloaksSetting(t *testing.T) {
	svc, id, owner := rivalGame(t, false, "Krell Varn", "merchant")
	ctx := context.Background()
	var got []bool
	playDay = func(ctx context.Context, d rivals.Day) (rivals.Report, error) {
		got = append(got, d.Cloaks)
		return rivals.PlayDay(ctx, d)
	}
	t.Cleanup(func() { playDay = rivals.PlayDay })
	hangUp(t, svc, id, owner)
	free(t, svc.Pool, id)
	if _, err := svc.Pool.Exec(ctx, `UPDATE universes SET rival_cloaks = true WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	hangUp(t, svc, id, owner)
	free(t, svc.Pool, id)
	if !slices.Equal(got, []bool{false, true}) {
		t.Errorf("rivals' Cloaks by slice: %v, want off by default, then on", got)
	}
}

// A player's first call of a new game day starts with the rivals' short
// slice, at the per-play limit, while the player's screen says so; the
// rest of their day comes after the call. A call the same day has none.
func TestRivalsMoveFirstOnANewDay(t *testing.T) {
	svc, id, owner := rivalGame(t, false, "Krell Varn", "merchant")
	ctx := context.Background()
	if err := universes.SetDayEnds(ctx, svc.Pool, id, universes.DayAllDone, 24); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var caps []int
	playDay = func(ctx context.Context, d rivals.Day) (rivals.Report, error) {
		mu.Lock()
		caps = append(caps, d.MaxTurns)
		mu.Unlock()
		return rivals.PlayDay(ctx, d)
	}
	t.Cleanup(func() { playDay = rivals.PlayDay })
	played := func() []int {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(caps)
	}

	hangUp(t, svc, id, owner) // the first day: no night, no slice before
	if got := played(); len(got) != 1 || got[0] == 20 {
		t.Fatalf("first call: slices capped %v, want one whole day after", got)
	}
	free(t, svc.Pool, id)
	err := pgx.BeginFunc(ctx, svc.Pool, func(tx pgx.Tx) error {
		_, err := universes.MarkDone(ctx, tx, id, owner, time.Now())
		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	// The next day's call: stay on until the game shows its first screen,
	// so the slice before it runs.
	mu.Lock()
	caps = nil
	mu.Unlock()
	turn, err := svc.OpenTurn(ctx, id, owner)
	if err != nil {
		t.Fatal(err)
	}
	var screen bytes.Buffer
	var smu sync.Mutex
	go func() {
		b := make([]byte, 4096)
		for {
			n, err := turn.Read(b)
			smu.Lock()
			screen.Write(b[:n])
			smu.Unlock()
			if err != nil {
				return
			}
		}
	}()
	shown := func() string { smu.Lock(); defer smu.Unlock(); return screen.String() }
	deadline := time.Now().Add(2 * time.Minute)
	for {
		s := shown()
		if i := strings.Index(s, "making their moves"); i >= 0 && len(s) > i+200 {
			break // the game's own screen came after the slice
		}
		if time.Now().After(deadline) {
			t.Fatalf("no slice before the call; screen:\n%s", s)
		}
		time.Sleep(50 * time.Millisecond)
	}
	turn.Hangup()
	if err := turn.Wait(); err != nil {
		t.Fatal(err)
	}
	if got := played(); len(got) != 2 || got[0] != 20 || got[1] == 20 {
		t.Errorf("new day's call: slices capped %v, want 20 before, then the whole day", got)
	}
	free(t, svc.Pool, id)
}
