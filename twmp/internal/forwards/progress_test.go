package forwards

import (
	"testing"

	"github.com/mrdon/twvault/twmp/internal/play"
)

// Each activity is a line with its own bar: a rival's fills with the
// turns it has used of those owed; a step with no measure has none
// (Max 0) until it's done. Done closes the last line.
func TestTrackerLines(t *testing.T) {
	steps := []play.ForwardStep{
		{Kind: play.StepRivals, Rivals: []play.RivalOwed{{Name: "A", Owed: 200}, {Name: "B", Owed: 0}, {Name: "C", Owed: 600}}},
		{Kind: play.StepRival, Rival: "A", Owed: 200},
		{Kind: play.StepRival, Rival: "A", Owed: 200, Used: 50},
		{Kind: play.StepRival, Rival: "A", Owed: 200, Used: 200, Done: true, Stopped: "out of turns"},
		{Kind: play.StepRival, Rival: "B", Done: true, Stopped: "sits out after an error"},
		{Kind: play.StepRival, Rival: "C", Owed: 600},
		{Kind: play.StepRival, Rival: "C", Owed: 600, Used: 120},
		{Kind: play.StepCalendar},
		{Kind: play.StepNight},
		{Kind: play.StepGrant},
		{Kind: play.StepSaved},
	}
	tr := newTracker()
	for _, s := range steps {
		fill := tr.apply(s)
		if want := !s.Done && s.Used > 0; fill != want {
			t.Errorf("%+v: fill %v", s, fill)
		}
		if s.Rival == "A" && s.Used == 50 {
			if l := tr.p.Lines[0]; l.Value != 50 || l.Max != 200 || l.State != LineActive {
				t.Errorf("A part way: %+v", l)
			}
		}
	}
	if !tr.p.Saved {
		t.Error("not saved")
	}
	tr.finish("It's Tuesday.", "")
	want := []Line{
		{"A: 200 of 200 turns, out of turns", LineDone, 200, 200},
		{"B: sits out after an error", LineDone, 1, 1},
		{"C: playing, 600 turns owed", LineDone, 600, 600}, // out of time: the calendar moved on
		{"Moving the calendar a day", LineDone, 0, 0},
		{"Running the night (extern)", LineDone, 0, 0},
		{"Granting turns", LineDone, 0, 0},
		{"Done", LineDone, 0, 0},
	}
	if len(tr.p.Lines) != len(want) {
		t.Fatalf("lines %+v", tr.p.Lines)
	}
	for i, l := range tr.p.Lines {
		if l != want[i] {
			t.Errorf("line %d: %+v, want %+v", i, l, want[i])
		}
	}
}

// After a call: the saves, then the rivals, each a line.
func TestTrackerCallEnd(t *testing.T) {
	tr := newTracker()
	for _, s := range []play.ForwardStep{
		{Kind: play.StepSaveGame}, {Kind: play.StepSaveHelper},
		{Kind: play.StepRivals, Rivals: []play.RivalOwed{{Name: "A", Owed: 10}}},
		{Kind: play.StepRival, Rival: "A", Owed: 10},
		{Kind: play.StepRival, Rival: "A", Owed: 10, Used: 10, Done: true},
		{Kind: play.StepSaveRivals}, {Kind: play.StepReplay},
	} {
		tr.apply(s)
	}
	tr.finish("", "Couldn't save the replay.")
	var got []string
	for _, l := range tr.p.Lines {
		got = append(got, l.Text+" "+l.State)
	}
	want := []string{"Saving the game done", "Saving your helper done", "A: 10 of 10 turns done",
		"Saving the rivals' moves done", "Saving the replay failed"}
	if len(got) != len(want) {
		t.Fatalf("lines %q", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("line %d: %q, want %q", i, got[i], want[i])
		}
	}
}
