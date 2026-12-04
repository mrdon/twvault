package tw103d

import (
	"fmt"

	"github.com/mrdon/twvault/internal/events"
)

// rankings lists the traders from the computer (C, L), by titles (T) or
// by values (V); the rankings event carries the list.
type rankings struct {
	st      *state
	by      string // t, v
	started bool
	listed  bool
	shown   bool
}

func newRankings(st *state, by string) (events.Actor, error) {
	switch by {
	case "", "values":
		return &rankings{st: st, by: "v"}, nil
	case "titles":
		return &rankings{st: st, by: "t"}, nil
	}
	return nil, fmt.Errorf("by: want values or titles, not %q", by)
}

func (r *rankings) Start() []string { return []string{events.PromptCommand, events.PromptComputer} }

func (r *rankings) Step(t *events.Turn, evs []events.Semantic) events.Step {
	if t == nil {
		if r.st.prompt.Kind == events.PromptComputer {
			r.started = true
			return keys("l")
		}
		return keys("c")
	}
	for _, e := range evs {
		if _, ok := e.(*events.Rankings); ok {
			r.shown = true
		}
	}
	switch t.Prompt.Kind {
	case events.PromptComputer:
		if !r.started {
			r.started = true
			return keys("l")
		}
		return keys("q")
	case events.PromptMenu:
		// "(T)itles or (V)alues": asked once.
		if r.started && !r.listed {
			r.listed = true
			return keys(r.by)
		}
	case events.PromptPause:
		return keys("\r")
	case events.PromptCommand:
		if r.shown {
			return ok()
		}
		return fail(events.ReasonUnexpected, "no rankings shown")
	}
	return unexpected(t)
}
