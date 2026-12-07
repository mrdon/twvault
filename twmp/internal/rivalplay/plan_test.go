package rivalplay

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/tw103d/rolling"
	"github.com/mrdon/twvault/twmp/internal/universes"
)

func TestOrderRotatesBySlice(t *testing.T) {
	// Each slice, the cursor moves on by the rivals that played: all
	// three played, so the next one goes first.
	cur := 0
	var firsts []int
	for range 6 {
		o := order(3, cur)
		if len(o) != 3 {
			t.Fatalf("order(3, %d) = %v", cur, o)
		}
		firsts = append(firsts, o[0])
		cur = nextCursor(cur, 3, 3)
	}
	if !slices.Equal(firsts, []int{0, 1, 2, 0, 1, 2}) {
		t.Errorf("first each slice: %v", firsts)
	}
}

func TestSkippedGoFirstNext(t *testing.T) {
	// Five rivals, two had their go: the third goes first next.
	cur := 3
	o := order(5, cur)
	next := order(5, nextCursor(cur, 5, 2))
	if next[0] != o[2] {
		t.Errorf("after %v with two played, next is %v: want %d first", o, next, o[2])
	}
	// Nobody fit at all still turns the order, so one stuck rival can't
	// keep the others out.
	if nextCursor(cur, 5, 0) == cur {
		t.Error("a slice where nobody played left the order as it was")
	}
	if got := nextCursor(4, 5, 5); got != 0 {
		t.Errorf("all played: cursor %d, want 0", got)
	}
}

// clock is a fake slice clock that each play moves on.
type clock struct{ t time.Duration }

func (c *clock) since() time.Duration { return c.t }

func TestBudgetSkipsWhoDoesntFit(t *testing.T) {
	c := &clock{}
	var played []int
	var walls []time.Duration
	// Each rival takes 4 s; a 10 s budget fits two and leaves 2 s, which
	// is just enough to start a third (minWall), whose game then runs out
	// of time; the fourth and fifth are skipped.
	gone, err := runSlice(context.Background(), []int{2, 3, 4, 0, 1}, 10*time.Second, c.since,
		func(_ context.Context, slot int, wall time.Duration) error {
			played, walls = append(played, slot), append(walls, wall)
			if wall < 4*time.Second {
				c.t += wall
				return errOutOfTime
			}
			c.t += 4 * time.Second
			return nil
		})
	if err != nil {
		t.Fatal(err)
	}
	if gone != 3 || !slices.Equal(played, []int{2, 3, 4}) {
		t.Errorf("played %v (gone %d), want [2 3 4]", played, gone)
	}
	if !slices.Equal(walls, []time.Duration{10 * time.Second, 6 * time.Second, 2 * time.Second}) {
		t.Errorf("walls %v: each rival gets what's left of the slice", walls)
	}

	// A budget smaller than minWall plays nobody.
	c.t = 0
	gone, _ = runSlice(context.Background(), []int{0}, time.Second, c.since,
		func(context.Context, int, time.Duration) error { t.Error("played"); return nil })
	if gone != 0 {
		t.Errorf("gone %d in a budget nobody fits", gone)
	}
}

func TestSliceStopsAtAnError(t *testing.T) {
	c := &clock{}
	boom := errors.New("boom")
	var played []int
	gone, err := runSlice(context.Background(), []int{0, 1, 2}, time.Minute, c.since,
		func(_ context.Context, slot int, _ time.Duration) error {
			played = append(played, slot)
			if slot == 1 {
				return boom
			}
			return nil
		})
	if !errors.Is(err, boom) || gone != 1 || !slices.Equal(played, []int{0, 1}) {
		t.Errorf("gone %d, played %v, err %v", gone, played, err)
	}
}

func TestRollingGrantHasNoBank(t *testing.T) {
	now := time.Date(2026, 12, 6, 12, 30, 0, 0, time.UTC)
	ago := func(d time.Duration) *time.Time { at := now.Add(-d); return &at }
	// A Merchant Cruiser in a 240-a-day game: 10 turns an hour.
	mc := rolling.Trader{Turns: 77, DayShare: 1, PerDay: 240}
	for _, c := range []struct {
		name  string
		tr    rolling.Trader
		hours int
		last  *time.Time
		limit int
		turns int
		at    time.Time
		play  bool
	}{
		// First run: one interval, whatever it held.
		{"first run", mc, 1, nil, 100, 10, now, true},
		{"first run, 4-hour refresh", mc, 4, nil, 100, 40, now, true},
		// Whole intervals only; the rest of one waits.
		{"2.5 hours", mc, 1, ago(150 * time.Minute), 100, 20, now.Add(-30 * time.Minute), true},
		{"under an interval", mc, 1, ago(40 * time.Minute), 100, 77, now.Add(-40 * time.Minute), false},
		// No bank: a long wait gives the slice's limit, and replaces what
		// it held; the waiting is used up, not carried.
		{"a day away", mc, 1, ago(24 * time.Hour), 100, 100, now, true},
		{"limit below a grant", mc, 4, ago(5 * time.Hour), 25, 25, now.Add(-time.Hour), true},
		// A Scout's day is twice as long.
		{"scout", rolling.Trader{Turns: 0, DayShare: 2, PerDay: 240}, 1, ago(time.Hour), 100, 20, now, true},
		// Destroyed: left alone, but logs in to be restarted as the game
		// allows; its clock starts again.
		{"destroyed", rolling.Trader{Turns: 5, DayShare: 1, PerDay: 240, Destroyed: true}, 1, ago(3 * time.Hour), 100, 5, now, true},
	} {
		turns, at, play := grant(c.tr, c.hours, c.last, now, c.limit)
		if turns != c.turns || !at.Equal(c.at) || play != c.play {
			t.Errorf("%s: %d turns, at %v, play %v; want %d, %v, %v", c.name, turns, at, play, c.turns, c.at, c.play)
		}
	}
}

func TestFailedRivalsSitOutThenGoLast(t *testing.T) {
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	recent, old := now.Add(-time.Hour), now.Add(-benchFor-time.Minute)
	rs := []universes.Rival{{Slot: 0}, {Slot: 1, LastErrorAt: &old}, {Slot: 2}, {Slot: 3, LastErrorAt: &recent}}
	if got := failedLast([]int{1, 2, 3, 0}, rs); !slices.Equal(got, []int{2, 0, 1, 3}) {
		t.Errorf("failedLast = %v", got)
	}
	if benched(rs[0], now) || benched(rs[1], now) || !benched(rs[3], now) {
		t.Error("only a rival that failed within benchFor sits out")
	}
	// The cursor failed sets puts the failing slot last.
	for slot := range 4 {
		if o := order(4, (slot+1)%4); o[3] != slot {
			t.Errorf("after slot %d failed the order is %v", slot, o)
		}
	}
}
