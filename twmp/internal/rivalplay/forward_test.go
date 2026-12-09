package rivalplay

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mrdon/twvault/twmp/internal/play"
	"github.com/mrdon/twvault/twmp/internal/rivals"
)

// A fast forward reports its steps as they happen: who plays with the
// turns each is owed, each rival starting and finishing with what it
// used and why it stopped, then the calendar, the night and the save.
// Every rival plays its whole day: one that runs out of its own time
// doesn't cut the others short, as a shared slice would.
func TestFastForwardReportsEveryRival(t *testing.T) {
	names := []string{"Krell Varn", "Madame Oro", "Old Sorrow"}
	svc, id, owner := rivalGame(t, false, names[0], "merchant", names[1], "baron", names[2], "merchant")
	ctx := context.Background()
	var mu sync.Mutex
	first := true
	playDay = func(ctx context.Context, d rivals.Day) (rivals.Report, error) {
		mu.Lock()
		slow := first
		first = false
		mu.Unlock()
		if slow {
			return rivals.Report{Name: d.Name, TurnsUsed: 7}, fmt.Errorf("quitting: %w", context.DeadlineExceeded)
		}
		return rivals.Report{Name: d.Name, TurnsUsed: 12, Stopped: "out of turns"}, nil
	}
	t.Cleanup(func() { playDay = rivals.PlayDay })
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	if _, err := svc.Pool.Exec(ctx, `UPDATE universe_members SET out_day = $2 WHERE universe_id = $1`,
		id, today); err != nil {
		t.Fatal(err)
	}

	var steps []play.ForwardStep
	if err := svc.FastForward(ctx, id, owner, func(s play.ForwardStep) { steps = append(steps, s) }); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, s := range steps {
		line := s.Kind
		switch {
		case s.Kind == play.StepRivals:
			for _, r := range s.Rivals {
				if r.Owed <= 0 {
					t.Errorf("%s owed %d turns", r.Name, r.Owed)
				}
			}
			line += fmt.Sprint(" ", len(s.Rivals))
		case s.Kind == play.StepRival && !s.Done:
			line += " start"
		case s.Kind == play.StepRival:
			line += fmt.Sprintf(" %d/%d %s", s.Used, s.Owed, s.Stopped)
		}
		got = append(got, line)
	}
	want := `rivals 3|rival start|rival 7/` + fmt.Sprint(steps[0].Rivals[0].Owed) + ` out of time|` +
		`rival start|rival 12/` + fmt.Sprint(steps[0].Rivals[1].Owed) + ` out of turns|` +
		`rival start|rival 12/` + fmt.Sprint(steps[0].Rivals[2].Owed) + ` out of turns|calendar|night|saved`
	if g := strings.Join(got, "|"); g != want {
		t.Errorf("steps:\n%s\nwant\n%s", g, want)
	}
}
