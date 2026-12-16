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

// One rival's failed day is kept to it: logged and recorded, and the
// others play on. Only the slice's own context ending stops everyone.
func TestOneRivalsFailureIsIsolated(t *testing.T) {
	c := &clock{}
	errs := map[int]string{}
	var played []int
	gone, err := runSlice(context.Background(), []int{0, 1, 2}, time.Minute, c.since,
		isolate(context.Background(), errs, func(_ context.Context, slot int, _ time.Duration) error {
			played = append(played, slot)
			if slot == 0 {
				return rivalFailed("Baron Bob", errors.New("login: unexpected"))
			}
			return nil
		}))
	if err != nil || gone != 3 || !slices.Equal(played, []int{0, 1, 2}) {
		t.Errorf("gone %d, played %v, err %v", gone, played, err)
	}
	if len(errs) != 1 || errs[0] != "rival Baron Bob: login: unexpected" {
		t.Errorf("errors kept: %v", errs)
	}

	ctx, cancel := context.WithCancel(context.Background())
	played, errs = nil, map[int]string{}
	_, err = runSlice(ctx, []int{0, 1}, time.Minute, c.since,
		isolate(ctx, errs, func(_ context.Context, slot int, _ time.Duration) error {
			played = append(played, slot)
			cancel()
			return context.Canceled
		}))
	if !errors.Is(err, context.Canceled) || !slices.Equal(played, []int{0}) {
		t.Errorf("shutting down: played %v, err %v", played, err)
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

// A rolling game's rival is granted turns by the players' rule: whole
// intervals added to what it holds, up to the game's bank of days, the
// first run only starting the clock. It plays when it holds more than
// it keeps back.
func TestRollingGrantIsAPlayers(t *testing.T) {
	now := time.Date(2026, 12, 6, 12, 30, 0, 0, time.UTC)
	ago := func(d time.Duration) *time.Time { at := now.Add(-d); return &at }
	mode := func(hours int) universes.TurnMode {
		return universes.TurnMode{Mode: universes.TurnsRolling, BankDays: 2, GrantHours: hours}
	}
	// A Merchant Cruiser in a 240-a-day game: 10 turns an hour, a bank
	// of 480.
	mc := func(held int) rolling.Trader { return rolling.Trader{Turns: held, DayShare: 1, PerDay: 240} }
	for _, c := range []struct {
		name  string
		tr    rolling.Trader
		hours int
		last  *time.Time
		turns int
		at    time.Time
		play  bool
	}{
		// First run: the game gave the new trader its day; the clock starts.
		{"first run", mc(77), 1, nil, 77, now, true},
		// Whole intervals only, added; the rest of one waits.
		{"2.5 hours", mc(77), 1, ago(150 * time.Minute), 97, now.Add(-30 * time.Minute), true},
		// What the slice before a call left is played after it.
		{"under an interval", mc(77), 1, ago(40 * time.Minute), 77, now.Add(-40 * time.Minute), true},
		{"nothing to play", mc(2), 1, ago(40 * time.Minute), 2, now.Add(-40 * time.Minute), false},
		// Away a while: a day's worth, banked up to the game's bank as a
		// player's, and no more.
		{"a day away", mc(2), 1, ago(24 * time.Hour), 242, now, true},
		{"five days away", mc(2), 1, ago(5 * 24 * time.Hour), 480, now, true},
		// A Scout's day is twice as long.
		{"scout", rolling.Trader{DayShare: 2, PerDay: 240}, 1, ago(time.Hour), 20, now, true},
		// Destroyed: left alone, but logs in to be restarted as the game
		// allows; its clock starts again.
		{"destroyed", rolling.Trader{Turns: 5, DayShare: 1, PerDay: 240, Destroyed: true}, 1, ago(3 * time.Hour), 5, now, true},
		// Destroyed today, so the game keeps it out ("You must wait for 1
		// day(s) to get back in."): nothing to log in for, whatever it
		// holds, and nothing banked.
		{"locked out", rolling.Trader{Turns: 500, DayShare: 1, PerDay: 240, Destroyed: true, WaitDays: 1}, 1, ago(3 * time.Hour), 500, now, false},
	} {
		turns, at, play := grant(c.tr, mode(c.hours), c.last, now)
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

func TestClassicOwedCountsTheRefill(t *testing.T) {
	for _, c := range []struct {
		name string
		tr   rolling.Trader
		want int
	}{
		{"yesterday's leftover", rolling.Trader{Turns: 16, DayShare: 1, PerDay: 1000, NewDay: true}, 1000},
		{"a bigger ship's share", rolling.Trader{Turns: 9, DayShare: 1.3, PerDay: 1000, NewDay: true}, 1300},
		{"more than a day held", rolling.Trader{Turns: 1500, DayShare: 1, PerDay: 1000, NewDay: true}, 1500},
		{"already in today", rolling.Trader{Turns: 16, DayShare: 1, PerDay: 1000}, 16},
		{"destroyed", rolling.Trader{Turns: 16, DayShare: 1, PerDay: 1000, NewDay: true, Destroyed: true}, 16},
	} {
		if got := classicOwed(c.tr); got != c.want {
			t.Errorf("%s: owed %d, want %d", c.name, got, c.want)
		}
	}
}
