package turns

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mrdon/twvault/twmp/internal/play"
	"github.com/mrdon/twvault/twmp/internal/universes"
)

// A game whose day ends when everyone's done: turns pin its calendar to
// the day Postgres keeps, the day after everyone's done runs its night
// on the next turn, and switching back to midnight unpins without
// turning the date back.
func TestDayEndsWhenDoneTurns(t *testing.T) {
	svc, key := realService(t)
	ctx := context.Background()
	owner, _ := newPlayer(t, svc.Pool)
	id := newUniverse(t, svc.Pool, key, owner)
	if err := universes.SetDayEnds(ctx, svc.Pool, id, universes.DayAllDone, 24); err != nil {
		t.Fatal(err)
	}
	today := gameNow(t, svc, key)
	clock := func(saved string) (string, string) {
		t.Helper()
		dir := restored(t, svc, saved)
		c, _ := os.ReadFile(filepath.Join(dir, ".tw-clock"))
		m, _ := os.ReadFile(filepath.Join(dir, ".tw-maintenance"))
		return strings.TrimSpace(string(c)), strings.TrimSpace(string(m))
	}
	play := func() *Turn {
		t.Helper()
		turn, err := svc.OpenTurn(ctx, id, owner)
		if err != nil {
			t.Fatal(err)
		}
		scr := watchScreen(turn)
		playToCommand(t, scr, turn)
		endTurn(t, scr, turn)
		return turn
	}

	turn := play()
	if c, _ := clock(turn.SavedKey()); c != "pin "+today.Format("2006-01-02") {
		t.Errorf("first day's clock %q, want pinned to today", c)
	}
	if turn.Nights() != 0 {
		t.Errorf("ran %d nights on the first day", turn.Nights())
	}
	err := pgx.BeginFunc(ctx, svc.Pool, func(tx pgx.Tx) error {
		ended, err := universes.MarkDone(ctx, tx, id, owner, today)
		if err == nil && !ended {
			t.Error("the only player is done and the day didn't end")
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	tomorrow := today.AddDate(0, 0, 1).Format("2006-01-02")
	turn = play()
	if turn.Nights() != 1 {
		t.Errorf("ran %d nights after the day ended, want 1", turn.Nights())
	}
	if c, m := clock(turn.SavedKey()); c != "pin "+tomorrow || m != tomorrow {
		t.Errorf("next day's clock %q, maintained %q; want both %s", c, m, tomorrow)
	}

	if err := universes.SetDayEnds(ctx, svc.Pool, id, universes.DayAtMidnight, 24); err != nil {
		t.Fatal(err)
	}
	turn = play()
	if c, _ := clock(turn.SavedKey()); c != "1" {
		t.Errorf("back to midnight a day ahead: clock %q, want an offset of 1", c)
	}
	if turn.Nights() != 0 {
		t.Errorf("unpinning ran %d nights", turn.Nights())
	}
}

// A player is done for the day when the call ends with no turns left or
// their ship destroyed; only in a game that pins its days.
func TestDoneDay(t *testing.T) {
	day := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		name   string
		pinned bool
		end    play.Ending
		done   bool
	}{
		{"turns left", true, play.Ending{HasTurns: true, TurnsLeft: 12}, false},
		{"out of turns", true, play.Ending{HasTurns: true, TurnsLeft: 0}, true},
		{"destroyed", true, play.Ending{Destroyed: true}, true},
		{"turns never shown", true, play.Ending{}, false},
		{"midnight game", false, play.Ending{HasTurns: true}, false},
	} {
		tr := &Turn{}
		if c.pinned {
			tr.day = &day
		}
		tr.end.last = c.end
		if got := tr.doneDay() != nil; got != c.done {
			t.Errorf("%s: done %v, want %v", c.name, got, c.done)
		}
	}
}
