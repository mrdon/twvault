// Package forwards runs a game's fast forward (play.Forwarder) as a
// background job, one at a time per game, and keeps its progress in
// Postgres for the game page (docs/server.md, "Fast forward"). The work
// after a player's call (turns.Service.CallEnd) keeps its progress the
// same way, so both pages show one log.
package forwards

import (
	"fmt"

	"github.com/mrdon/twvault/twmp/internal/play"
)

// Line states.
const (
	LineActive = "active"
	LineDone   = "done"
	LineFailed = "failed"
)

// Line is one activity in the page's log, with its own bar: Value of
// Max (a rival's turns used of those owed), or, with Max 0, a step
// whose length isn't known: a sweep while active, full once done.
type Line struct {
	Text  string `json:"text"`
	State string `json:"state"`
	Value int    `json:"value,omitempty"`
	Max   int    `json:"max,omitempty"`
}

// Progress is what the page shows of a job: the log.
type Progress struct {
	Lines []Line `json:"lines"`
	// Saved: the new day stands, whatever happens after.
	Saved  bool   `json:"saved"`
	Result string `json:"result,omitempty"`
	Error  string `json:"error,omitempty"`
}

// tracker turns steps into Progress.
type tracker struct {
	p    Progress
	line map[string]int // the log line of each rival
}

func newTracker() *tracker { return &tracker{line: map[string]int{}} }

// begin closes the active line and opens text.
func (t *tracker) begin(text string, max int) {
	t.closeActive(LineDone)
	t.p.Lines = append(t.p.Lines, Line{Text: text, State: LineActive, Max: max})
}

func (t *tracker) closeActive(state string) {
	for i := range t.p.Lines {
		if l := &t.p.Lines[i]; l.State == LineActive {
			l.State = state
			if state == LineDone && l.Max > 0 {
				l.Value = l.Max
			}
		}
	}
}

// apply records a step. It says whether the step changed only a bar's
// fill, which needn't be saved at once.
func (t *tracker) apply(s play.ForwardStep) (fill bool) {
	switch s.Kind {
	case play.StepRival:
		i, ok := t.line[s.Rival]
		switch {
		case !s.Done && s.Used > 0 && ok:
			t.p.Lines[i].Value = min(s.Used, t.p.Lines[i].Max)
			return true
		case !s.Done:
			t.begin(fmt.Sprintf("%s: playing, %d turns owed", s.Rival, s.Owed), max(s.Owed, 0))
			t.line[s.Rival] = len(t.p.Lines) - 1
			return false
		}
		text, state := rivalOutcome(s)
		l := Line{Text: text, State: state, Value: s.Used, Max: max(s.Owed, s.Used)}
		if state == LineDone && l.Max == 0 {
			l.Value, l.Max = 1, 1 // nothing to play: a full bar, done
		}
		if ok {
			t.p.Lines[i] = l
		} else {
			t.closeActive(LineDone)
			t.p.Lines = append(t.p.Lines, l)
		}
	case play.StepCalendar:
		t.begin("Moving the calendar a day", 0)
	case play.StepNight:
		t.begin("Running the night (extern)", 0)
	case play.StepGrant:
		t.begin("Granting turns", 0)
	case play.StepSaved:
		t.p.Saved = true
	case play.StepSaveGame:
		t.begin("Saving the game", 0)
	case play.StepSaveHelper:
		t.begin("Saving your helper", 0)
	case play.StepSaveRivals:
		t.begin("Saving the rivals' moves", 0)
	case play.StepReplay:
		t.begin("Saving the replay", 0)
	}
	return false
}

// finish ends the job: done with result, or failed with msg.
func (t *tracker) finish(result string, failed string) {
	if failed != "" {
		t.closeActive(LineFailed)
		t.p.Error = failed
		return
	}
	t.closeActive(LineDone)
	t.p.Lines = append(t.p.Lines, Line{Text: "Done", State: LineDone})
	t.p.Result = result
}

// rivalOutcome is a finished rival's line.
func rivalOutcome(s play.ForwardStep) (string, string) {
	switch {
	case s.Err != "":
		return fmt.Sprintf("%s: %d of %d turns, error: %s", s.Rival, s.Used, s.Owed, s.Err), LineFailed
	case s.Owed == 0 && s.Used == 0:
		return fmt.Sprintf("%s: %s", s.Rival, s.Stopped), LineDone
	case s.Stopped != "":
		return fmt.Sprintf("%s: %d of %d turns, %s", s.Rival, s.Used, s.Owed, s.Stopped), LineDone
	}
	return fmt.Sprintf("%s: %d of %d turns", s.Rival, s.Used, s.Owed), LineDone
}
