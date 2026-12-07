package turns

import (
	"bytes"
	"context"
	"math"
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/tw103d/fixes"
	"github.com/mrdon/twvault/internal/tw103d/rolling"
	records "github.com/mrdon/twvault/internal/tw103d/twdata"
	"github.com/mrdon/twvault/twmp/internal/snapshot"
	"github.com/mrdon/twvault/twmp/internal/universes"
)

var t0 = time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC)

func grantOf(bank, hours int, at *time.Time, since time.Duration) rollingGrant {
	return rollingGrant{mode: universes.TurnMode{Mode: universes.TurnsRolling, BankDays: bank, GrantHours: hours},
		now: t0.Add(since), at: at}
}

func TestGrant(t *testing.T) {
	start := t0
	mc := func(turns int) rolling.Trader { return rolling.Trader{Turns: turns, DayShare: 1, PerDay: 240} } // 10 an hour
	for _, c := range []struct {
		name    string
		g       rollingGrant
		tr      rolling.Trader
		turns   int
		advance time.Duration // of the grant time from t0
	}{
		{"first grant starts the clock", grantOf(2, 1, nil, 5*time.Hour), mc(50), 50, 5 * time.Hour},
		{"whole hours", grantOf(2, 1, &start, 5*time.Hour+30*time.Minute), mc(50), 100, 5 * time.Hour},
		{"not an hour yet", grantOf(2, 1, &start, 59*time.Minute), mc(50), 50, 0},
		{"4h blocks: not one yet", grantOf(2, 4, &start, 3*time.Hour+59*time.Minute), mc(50), 50, 0},
		{"4h blocks: two", grantOf(2, 4, &start, 9*time.Hour), mc(50), 130, 8 * time.Hour},
		{"a day at a time", grantOf(3, 24, &start, 47*time.Hour), mc(50), 290, 24 * time.Hour},
		{"Scout: twice the turns", grantOf(2, 1, &start, 3*time.Hour), rolling.Trader{Turns: 0, DayShare: 2, PerDay: 240}, 60, 3 * time.Hour},
		// Half of 120 is 2.5 an hour: 7 in 3 hours, worth 2h48m; the
		// half turn stays on the clock.
		{"half a day: a fraction carried", grantOf(2, 1, &start, 3*time.Hour),
			rolling.Trader{Turns: 0, DayShare: 0.5, PerDay: 120}, 7, 2*time.Hour + 48*time.Minute},
		{"capped at the bank", grantOf(2, 1, &start, 5*time.Hour), mc(470), 480, 5 * time.Hour},
		{"full: nothing, the clock restarts", grantOf(2, 1, &start, 5*time.Hour), mc(480), 480, 5 * time.Hour},
		{"over the bank: kept", grantOf(1, 1, &start, 5*time.Hour), mc(300), 300, 5 * time.Hour},
		{"destroyed: nothing, the clock restarts", grantOf(2, 1, &start, 5*time.Hour),
			rolling.Trader{Turns: 10, DayShare: 1, PerDay: 240, Destroyed: true}, 10, 5 * time.Hour},
		{"under a turn: the time is kept", grantOf(2, 1, &start, time.Hour), rolling.Trader{Turns: 3, DayShare: 1, PerDay: 10}, 3, 0},
		{"a clock behind the grant", grantOf(2, 1, &start, -time.Hour), mc(50), 50, 0},
		{"the turns word's limit", grantOf(3, 24, &start, 72*time.Hour), rolling.Trader{Turns: 0, DayShare: 2, PerDay: 9999}, rolling.MaxTurns, 72 * time.Hour},
	} {
		turns, at := c.g.grant(c.tr)
		if turns != c.turns || !at.Equal(t0.Add(c.advance)) {
			t.Errorf("%s: %d turns, granted to %v; want %d, %v", c.name, turns, at.Sub(t0), c.turns, c.advance)
		}
	}
}

// Hourly calls at 250 a day (10.42 an hour) lose no fraction of a turn
// for long: what isn't paid out stays on the clock.
func TestGrantCarriesFractions(t *testing.T) {
	at, turns := t0, 0
	for h := 1; h <= 48; h++ {
		g := grantOf(3, 1, &at, time.Duration(h)*time.Hour)
		turns, at = g.grant(rolling.Trader{Turns: turns, DayShare: 1, PerDay: 250})
	}
	// 48 hours are worth 500; at most an hour's worth waits.
	if turns < 490 || turns > 500 || t0.Add(48*time.Hour).Sub(at) >= 2*time.Hour {
		t.Errorf("48 hourly grants: %d turns, %v on the clock", turns, t0.Add(48*time.Hour).Sub(at))
	}
}

// A rolling game, played: a new trader gets the game's day and no
// grant; their next call starts the clock; the one after, five and a
// half hours on, gets five hours of turns before the game starts, and
// the call's save keeps both the turns and the half hour.
func TestRollingTurnsOnOpen(t *testing.T) {
	svc, key := realService(t)
	ctx := context.Background()
	owner, _ := newPlayer(t, svc.Pool)

	// The universe as a rolling game's Big Bang patches it.
	dir := restored(t, svc, key)
	if err := fixes.Apply(dir, []string{fixes.RollingTurns}); err != nil {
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
	patched := key + "-rolling"
	if err := svc.Blobs.Put(ctx, patched, bytes.NewReader(data)); err != nil {
		t.Fatal(err)
	}
	id := newUniverse(t, svc.Pool, patched, owner)
	if _, err := svc.Pool.Exec(ctx, `UPDATE universes SET turn_mode = 'rolling', bank_days = 2, grant_hours = 1
		WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	grantedAt := func() *time.Time {
		t.Helper()
		var at *time.Time
		if err := svc.Pool.QueryRow(ctx, `SELECT turns_granted_at FROM universe_members
			WHERE universe_id = $1 AND user_id = $2`, id, owner).Scan(&at); err != nil {
			t.Fatal(err)
		}
		return at
	}
	call := func() (*Turn, int) {
		t.Helper()
		turn, err := svc.OpenTurn(ctx, id, owner)
		if err != nil {
			t.Fatal(err)
		}
		scr := watchScreen(turn)
		playToCommand(t, scr, turn)
		if _, err := turn.Write([]byte("i")); err != nil {
			t.Fatal(err)
		}
		playToCommand(t, scr, turn)
		endTurn(t, scr, turn)
		e := turn.Ending()
		if !e.HasTurns {
			t.Fatal("the call never showed the turns left")
		}
		return turn, e.TurnsLeft
	}

	_, first := call()
	if at := grantedAt(); at != nil {
		t.Errorf("a new trader's call started the clock at %v", at)
	}
	turn, left := call()
	at := grantedAt()
	if left != first || at == nil || time.Since(*at) > time.Minute {
		t.Fatalf("second call: %d turns (had %d), clock %v", left, first, at)
	}

	// Five and a half hours later, by the clock.
	if _, err := svc.Pool.Exec(ctx, `UPDATE universe_members SET turns_granted_at = now() - interval '5 hours 30 minutes'
		WHERE universe_id = $1 AND user_id = $2`, id, owner); err != nil {
		t.Fatal(err)
	}
	before := *grantedAt()
	saved := restored(t, svc, turn.SavedKey())
	g, err := records.ReadGame(saved)
	if err != nil {
		t.Fatal(err)
	}
	mc, err := records.ShipClasses.Read(saved, 1) // a new trader's Merchant Cruiser
	if err != nil {
		t.Fatal(err)
	}
	perHour := mc.DayShare() * float64(g.TurnsPerDay) / 24
	add := int(math.Floor(perHour * 5))
	_, got := call()
	t.Logf("%d turns, then %d after 5.5 hours at %.2f an hour", left, got, perHour)
	if add == 0 || got <= left {
		t.Errorf("nothing granted: %d turns, then %d", left, got)
	}
	if want := min(left+add, 2*g.TurnsPerDay); got != want {
		t.Errorf("after 5.5 hours: %d turns, want %d", got, want)
	}
	worth := time.Duration(float64(add) / perHour * float64(time.Hour))
	if now := *grantedAt(); now.Sub(before.Add(worth)).Abs() > time.Millisecond {
		t.Errorf("the clock moved %v, want %v", now.Sub(before), worth)
	}
}
