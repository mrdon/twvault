// Package forwards runs a game's fast forward (play.Forwarder) as a
// background job, one at a time per game, and keeps its progress in
// Postgres for the game page (docs/server.md, "Fast forward").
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

// Line is one step in the page's log.
type Line struct {
	Text  string `json:"text"`
	State string `json:"state"`
}

// Progress is what the page shows of a fast forward: the bar (Value of
// Max, Max 0 until the work is known) and the log.
type Progress struct {
	Value int    `json:"value"`
	Max   int    `json:"max"`
	Lines []Line `json:"lines"`
	// Saved: the new day stands, whatever happens after.
	Saved  bool   `json:"saved"`
	Result string `json:"result,omitempty"`
	Error  string `json:"error,omitempty"`
}

// Fixed steps' weights, in units of the rivals' turns (unit): small
// beside the rivals, whose days are most of the time.
const (
	wCalendar = 1
	wNight    = 3
	wGrant    = 1
	wSave     = 1
	wFixed    = wCalendar + wNight + wGrant + wSave
)

// tracker turns steps into Progress. Rivals weigh what they are owed;
// a step's weight counts once the next begins, so Value only grows.
type tracker struct {
	p    Progress
	unit int
	owed map[string]int // by rival, for its weight
	line map[string]int // the log line of each rival
}

func newTracker() *tracker { return &tracker{owed: map[string]int{}, line: map[string]int{}} }

// plan fixes the total once the work is known: the rivals' turns, or
// (with none) the fixed steps alone.
func (t *tracker) plan(rivals []play.RivalOwed) {
	if t.p.Max > 0 {
		return
	}
	total := 0
	for _, r := range rivals {
		n := max(r.Owed, 1)
		t.owed[r.Name] = n
		total += n
	}
	t.unit = max(1, total/16)
	t.p.Max = total + wFixed*t.unit
}

func (t *tracker) add(n int) { t.p.Value = min(t.p.Value+n, t.p.Max) }

// begin closes the active line and opens text.
func (t *tracker) begin(text string) {
	t.closeActive(LineDone)
	t.p.Lines = append(t.p.Lines, Line{Text: text, State: LineActive})
}

func (t *tracker) closeActive(state string) {
	for i := range t.p.Lines {
		if t.p.Lines[i].State == LineActive {
			t.p.Lines[i].State = state
		}
	}
}

// moveTo starts a fixed step, counting the done weight before it.
func (t *tracker) moveTo(done int) {
	t.plan(nil)
	t.p.Value = max(t.p.Value, min(done, t.p.Max))
}

// apply records a step.
func (t *tracker) apply(s play.ForwardStep) {
	switch s.Kind {
	case play.StepRivals:
		t.plan(s.Rivals)
	case play.StepRival:
		t.plan(nil)
		if !s.Done {
			t.begin(fmt.Sprintf("%s: playing, %d turns owed", s.Rival, s.Owed))
			t.line[s.Rival] = len(t.p.Lines) - 1
			return
		}
		text, state := rivalOutcome(s)
		if i, ok := t.line[s.Rival]; ok {
			t.p.Lines[i] = Line{Text: text, State: state}
		} else {
			t.closeActive(LineDone)
			t.p.Lines = append(t.p.Lines, Line{Text: text, State: state})
		}
		t.add(t.owed[s.Rival])
		delete(t.owed, s.Rival)
	case play.StepCalendar:
		t.moveTo(t.rivalsWeight())
		t.begin("Moving the calendar a day")
	case play.StepNight:
		t.moveTo(t.rivalsWeight() + wCalendar*t.unit)
		t.begin("Running the night (extern)")
	case play.StepGrant:
		t.moveTo(t.rivalsWeight() + (wCalendar+wNight)*t.unit)
		t.begin("Granting turns")
	case play.StepSaved:
		t.moveTo(t.p.Max - wSave*t.unit)
		t.p.Saved = true
	}
}

// rivalsWeight is the whole rivals' share, whoever played.
func (t *tracker) rivalsWeight() int { return t.p.Max - wFixed*t.unit }

// finish ends the job: done with result, or failed with msg.
func (t *tracker) finish(result string, failed string) {
	if failed != "" {
		t.closeActive(LineFailed)
		t.p.Error = failed
		return
	}
	t.plan(nil)
	t.closeActive(LineDone)
	t.p.Lines = append(t.p.Lines, Line{Text: "Done", State: LineDone})
	t.p.Value, t.p.Result = t.p.Max, result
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
