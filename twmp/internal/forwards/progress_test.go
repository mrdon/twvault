package forwards

import (
	"testing"

	"github.com/mrdon/twvault/twmp/internal/play"
)

// The bar only grows: rivals weigh the turns they are owed, counted as
// each finishes; the fixed steps a little each; a rival the time ran
// out on still counts once the calendar moves; Done fills it.
func TestTrackerMonotonic(t *testing.T) {
	steps := []play.ForwardStep{
		{Kind: play.StepRivals, Rivals: []play.RivalOwed{{Name: "A", Owed: 200}, {Name: "B", Owed: 0}, {Name: "C", Owed: 600}}},
		{Kind: play.StepRival, Rival: "A", Owed: 200},
		{Kind: play.StepRival, Rival: "A", Owed: 200, Used: 200, Done: true, Stopped: "out of turns"},
		{Kind: play.StepRival, Rival: "B", Done: true, Stopped: "sits out after an error"},
		{Kind: play.StepRival, Rival: "C", Owed: 600},
		{Kind: play.StepCalendar},
		{Kind: play.StepNight},
		{Kind: play.StepGrant},
		{Kind: play.StepSaved},
	}
	tr := newTracker()
	last := 0
	for _, s := range steps {
		tr.apply(s)
		if tr.p.Value < last || tr.p.Value > tr.p.Max {
			t.Fatalf("after %s: %d of %d, was %d", s.Kind, tr.p.Value, tr.p.Max, last)
		}
		last = tr.p.Value
	}
	if tr.p.Max != 801+wFixed*50 || tr.p.Value != tr.p.Max-wSave*50 || !tr.p.Saved {
		t.Errorf("saved: %d of %d", tr.p.Value, tr.p.Max)
	}
	tr.finish("It's Tuesday.", "")
	if tr.p.Percent() != 100 || tr.p.Lines[len(tr.p.Lines)-1].Text != "Done" {
		t.Errorf("done: %d%% %v", tr.p.Percent(), tr.p.Lines)
	}
	want := []string{"A: 200 of 200 turns, out of turns", "B: sits out after an error", "C: playing, 600 turns owed",
		"Moving the calendar a day", "Running the night (extern)", "Granting turns", "Done"}
	for i, l := range tr.p.Lines {
		if l.Text != want[i] || l.State != LineDone {
			t.Errorf("line %d: %+v, want %q done", i, l, want[i])
		}
	}
}

// Without rivals, the fixed steps alone make the bar.
func TestTrackerNoRivals(t *testing.T) {
	tr := newTracker()
	tr.apply(play.ForwardStep{Kind: play.StepCalendar})
	tr.apply(play.ForwardStep{Kind: play.StepNight})
	if tr.p.Max != wFixed || tr.p.Value != wCalendar {
		t.Errorf("%d of %d", tr.p.Value, tr.p.Max)
	}
	tr.finish("", "Couldn't fast forward.")
	if tr.p.Lines[1].State != LineFailed || tr.p.Error == "" {
		t.Errorf("failed: %+v", tr.p)
	}
}

// The bar shows a tenth from the start, so it moves at once.
func TestShownStartsAtATenth(t *testing.T) {
	for _, c := range []struct{ v, max, want int }{{0, 0, 100}, {0, 50, 100}, {25, 50, 550}, {50, 50, 1000}, {60, 50, 1000}} {
		if got := (Progress{Value: c.v, Max: c.max}).Shown(); got != c.want {
			t.Errorf("Shown(%d of %d) = %d, want %d", c.v, c.max, got, c.want)
		}
	}
}
