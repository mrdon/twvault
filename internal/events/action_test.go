package events

import (
	"encoding/json"
	"errors"
	"testing"
	"time"
)

// fakeActions has one action, "go": M, the sector at the number prompt,
// done at the command prompt after.
type fakeActions struct{ turns int }

func (f *fakeActions) Turn(*Turn, []Semantic) { f.turns++ }

func (f *fakeActions) New(name string, line []byte) (Actor, error) {
	if name == "escape" {
		return &quitActor{}, nil
	}
	if name != "go" {
		return nil, errors.New("unknown action " + name)
	}
	var a struct{ Sector string }
	json.Unmarshal(line, &a)
	return &goActor{to: a.Sector}, nil
}

type goActor struct {
	to    string
	asked bool
}

// quitActor is a fake escape: q until the command prompt.
type quitActor struct{}

func (quitActor) Start() []string { return nil }

func (quitActor) Step(t *Turn, _ []Semantic) Step {
	if t != nil && t.Prompt.Kind == PromptCommand {
		return Step{Done: &Done{OK: true}}
	}
	return Step{Keys: "q"}
}

func (g *goActor) Start() []string { return []string{PromptCommand} }

func (g *goActor) Step(t *Turn, _ []Semantic) Step {
	switch {
	case t == nil:
		return Step{Keys: "m"}
	case t.Prompt.Kind == PromptNumber:
		g.asked = true
		return Step{Keys: g.to + "\r"}
	case t.Prompt.Kind == PromptCommand && g.asked:
		return Step{Done: &Done{OK: true}}
	}
	return Step{Done: &Done{Reason: ReasonUnexpected}}
}

func init() {
	RegisterActions(func(Session) Actions { return &fakeActions{} }, "test-actions")
}

func actionLog(t *testing.T) (*Log, *game, func() []map[string]any) {
	l, buf, _ := newTestLog()
	l.Start(Session{Version: "test-actions", Player: "Tester"}, 1)
	g := &game{l: l}
	l.SetInput(g.input)
	return l, g, func() []map[string]any { return events(t, buf) }
}

func dones(evs []map[string]any) []map[string]any {
	var out []map[string]any
	for _, e := range evs {
		if e["type"] == TypeDone {
			out = append(out, e)
		}
	}
	return out
}

func TestDoRuns(t *testing.T) {
	l, g, evs := actionLog(t)
	l.Output([]byte("Command [TL=00:00:00] (?=Help)? "))
	l.Command([]byte(`{"type":"do","id":"d1","action":"go","sector":"83"}`))
	l.Command([]byte(`{"type":"send","id":"s1","keys":"i"}`))
	l.Waiting() // cuts the prompt's turn, starts d1, types m
	if len(g.typed) != 1 || g.typed[0] != "m" {
		t.Fatalf("typed = %q", g.typed)
	}
	l.Output([]byte("M\r\nTo which Sector [1] ? "))
	l.Waiting() // the number prompt: 83 is typed, s1 waits
	if len(g.typed) != 2 || g.typed[1] != "83\r" {
		t.Fatalf("typed = %q", g.typed)
	}
	l.Output([]byte("83\r\nSector  : 83\r\nCommand [TL=00:00:00] (?=Help)? "))
	l.Waiting() // d1 is done, then s1 is typed
	if len(g.typed) != 3 || g.typed[2] != "i" {
		t.Fatalf("typed = %q", g.typed)
	}
	all := evs()
	d := dones(all)
	if len(d) != 1 || d[0]["id"] != "d1" || d[0]["ok"] != true || d[0]["action"] != "go" || d[0]["seq"] != 3.0 {
		t.Fatalf("done = %v", d)
	}
	// done comes before its turn's turn_end; the action's turns are
	// replies to it.
	var order []string
	for _, e := range all {
		switch e["type"] {
		case TypeTurn:
			order = append(order, "turn:"+str(e["in_reply_to"]))
		case TypeDone, TypeTurnEnd:
			order = append(order, e["type"].(string))
		}
	}
	want := []string{"turn:", "turn_end", "turn:d1", "turn_end", "turn:d1", "done", "turn_end"}
	if len(order) != len(want) {
		t.Fatalf("order = %v", order)
	}
	for i := range want {
		if order[i] != want[i] {
			t.Fatalf("order = %v, want %v", order, want)
		}
	}
}

func str(v any) string {
	s, _ := v.(string)
	return s
}

// An action waits for a prompt it starts at, as wait_for does.
func TestDoWaitsForItsPrompt(t *testing.T) {
	l, g, _ := actionLog(t)
	l.Output([]byte("Do you want to pay it? (Y/N) "))
	l.Command([]byte(`{"type":"do","id":"d1","action":"go","sector":"5"}`))
	l.Waiting()
	if len(g.typed) != 0 {
		t.Fatalf("typed at a Y/N prompt: %q", g.typed)
	}
	typeAt(l, "y", "Yes\r\nCommand [TL=00:00:00] (?=Help)? ")
	if len(g.typed) != 1 || g.typed[0] != "m" {
		t.Fatalf("typed = %q", g.typed)
	}
}

// Bad do commands are rejected with an error; accepted ones always end
// with done, even when aborted or timed out.
func TestDoRejectAbortTimeout(t *testing.T) {
	l, _, evs := actionLog(t)
	l.Command([]byte(`{"type":"do","id":"x","action":"fly"}`))
	l.Command([]byte(`{"type":"do","id":"y"}`))
	errs := 0
	for _, e := range evs() {
		if e["type"] == TypeError {
			errs++
		}
	}
	if errs != 2 {
		t.Fatalf("errors = %d, want 2: %v", errs, evs())
	}

	l.Output([]byte("Command [TL=00:00:00] (?=Help)? "))
	l.Command([]byte(`{"type":"do","id":"a","action":"go","sector":"5"}`))
	l.Waiting() // started, m typed
	l.Abort()
	d := dones(evs())
	if len(d) != 1 || d[0]["id"] != "a" || d[0]["reason"] != ReasonAborted {
		t.Fatalf("done = %v", d)
	}

	l2, buf2, clk := newTestLog()
	l2.Start(Session{Version: "test-actions", Player: "Tester"}, 1)
	l2.SetInput((&game{l: l2}).input)
	l2.Output([]byte("Planet command (?=help) [D] "))
	l2.Command([]byte(`{"type":"do","id":"t","action":"go","sector":"5","timeout_ms":1000}`))
	l2.Waiting()
	clk.t = clk.t.Add(2 * time.Second)
	l2.Waiting()
	d = dones(events(t, buf2))
	if len(d) != 1 || d[0]["reason"] != ReasonTimeout {
		t.Fatalf("done = %v", d)
	}
}

func TestDoWithoutActions(t *testing.T) {
	l, buf, _ := newTestLog()
	l.Start(Session{Version: "nosuch", Player: "Tester"}, 1)
	if err := l.Do(Do{Type: TypeDo, Action: "go"}, nil); err == nil {
		t.Error("want an error for a version without actions")
	}
	_ = buf
}
