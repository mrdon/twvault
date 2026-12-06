package universes_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mrdon/twvault/internal/tw103d/settings"
	"github.com/mrdon/twvault/twmp/internal/universes"
)

// A game whose day ends when everyone's done: the first turn writes down
// the game's date, the day ends once every member is done (not before,
// and only for the day they finished), and a passed deadline ends it
// anyway.
func TestDayEndsWhenAllDone(t *testing.T) {
	ctx := context.Background()
	s := newService(t, fakeBang)
	owner, player := newUser(t, s), newUser(t, s)
	id, err := s.Create(ctx, owner, universes.Spec{Name: "Quick", Visibility: universes.Public, Settings: settings.Values{}})
	if err != nil {
		t.Fatal(err)
	}
	waitDone(t, s, id, 10*time.Second)
	if err := universes.Join(ctx, s.Pool, id, player); err != nil {
		t.Fatal(err)
	}
	get := func(who string) *universes.Universe {
		t.Helper()
		u, err := universes.Get(ctx, s.Pool, id, who)
		if err != nil {
			t.Fatal(err)
		}
		return u
	}
	if u := get(owner); u.DayEnds != universes.DayAtMidnight || u.DayHours != 24 {
		t.Fatalf("default day: %q after %d hours", u.DayEnds, u.DayHours)
	}
	gameNow := time.Date(2026, 12, 5, 21, 0, 0, 0, time.Local)
	if day, err := universes.DayFor(ctx, s.Pool, id, gameNow); err != nil || day != nil {
		t.Fatalf("midnight game pinned to %v (%v)", day, err)
	}
	if err := universes.SetDayEnds(ctx, s.Pool, id, "sometimes", 24); !errors.Is(err, universes.ErrBadDay) {
		t.Errorf("bad choice: %v", err)
	}
	if err := universes.SetDayEnds(ctx, s.Pool, id, universes.DayAllDone, 0); !errors.Is(err, universes.ErrBadDay) {
		t.Errorf("0-hour deadline: %v", err)
	}
	if err := universes.SetDayEnds(ctx, s.Pool, id, universes.DayAllDone, 12); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := get(owner).Today(time.Now()); ok {
		t.Error("a day before any turn read the game's date")
	}
	day, err := universes.DayFor(ctx, s.Pool, id, gameNow)
	if err != nil || day == nil || day.Format("2006-01-02") != "2026-12-05" {
		t.Fatalf("first day %v (%v), want the game's own date", day, err)
	}
	if d, _, ok := get(owner).Today(time.Now()); !ok || d.Format("2006-01-02") != "2026-12-05" {
		t.Fatalf("today %v %v", d, ok)
	}

	done := func(who string, day time.Time) (ended bool) {
		t.Helper()
		err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
			var err error
			ended, err = universes.MarkDone(ctx, tx, id, who, day)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		return ended
	}
	if done(owner, *day) {
		t.Fatal("the day ended with a player still playing")
	}
	if u := get(owner); !u.DoneToday(time.Now()) {
		t.Error("owner not done after MarkDone")
	}
	if get(player).DoneToday(time.Now()) {
		t.Error("player done without finishing")
	}
	if done(player, day.AddDate(0, 0, -1)) {
		t.Error("finishing a day already over ended today")
	}
	if !done(player, *day) {
		t.Fatal("the day didn't end when everyone was done")
	}
	next, err := universes.DayFor(ctx, s.Pool, id, gameNow)
	if err != nil || next.Format("2006-01-02") != "2026-12-06" {
		t.Fatalf("after everyone's done: %v (%v), want the next day", next, err)
	}
	if u := get(owner); u.DoneToday(time.Now()) {
		t.Error("still done on the new day")
	}

	// Nobody finishes for 25 hours of a 12-hour deadline: two days pass.
	if _, err := s.Pool.Exec(ctx, `UPDATE universes SET day_started_at = now() - interval '25 hours' WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if d, _, _ := get(owner).Today(time.Now()); d.Format("2006-01-02") != "2026-12-08" {
		t.Errorf("Today after two deadlines: %v", d)
	}
	rolled, err := universes.DayFor(ctx, s.Pool, id, gameNow)
	if err != nil || rolled.Format("2006-01-02") != "2026-12-08" {
		t.Fatalf("after two deadlines: %v (%v)", rolled, err)
	}
	if _, deadline, _ := get(owner).Today(time.Now()); time.Until(deadline) > 12*time.Hour || time.Until(deadline) < 10*time.Hour {
		t.Errorf("deadline in %v, want about 11 hours", time.Until(deadline))
	}

	// Back to midnight: the game's date is handed back to the host.
	if err := universes.SetDayEnds(ctx, s.Pool, id, universes.DayAtMidnight, 24); err != nil {
		t.Fatal(err)
	}
	if u := get(owner); u.GameDay != nil || u.DayStartedAt != nil {
		t.Errorf("midnight game still keeps a day: %v %v", u.GameDay, u.DayStartedAt)
	}
}
