package tw103d

import (
	"fmt"
	"strings"

	"github.com/mrdon/twvault/internal/events"
)

// move warps to a sector: M, the sector at "To which Sector", then, for
// one not next door, the autopilot in express mode.
type move struct {
	st    *state
	to    int
	asked bool  // the sector was typed
	path  []int // the autopilot's course
}

func (m *move) Start() []string { return []string{events.PromptCommand} }

func (m *move) Step(t *events.Turn, evs []events.Semantic) events.Step {
	if t == nil {
		if m.st.sector == m.to {
			return m.arrived()
		}
		return keys("m")
	}
	for _, e := range evs {
		if c, ok := e.(*events.Course); ok && c.To == m.to {
			m.path = c.Path
		}
	}
	if noticeOf(evs, "no_turns") != nil {
		return fail(events.ReasonNoTurns, "no turns left")
	}
	line := strings.TrimSpace(t.Prompt.Line)
	switch t.Prompt.Kind {
	case events.PromptNumber:
		if strings.HasPrefix(line, "To which Sector") && !m.asked {
			m.asked = true
			return keys(fmt.Sprint(m.to, "\r"))
		}
	case events.PromptYesNo:
		switch {
		case strings.Contains(line, "Autopilot"):
			// "(Y/N/Single step/Express)": express does not stop at
			// each port on the way to ask.
			return keys("e")
		case strings.Contains(line, "warp there"), strings.Contains(line, "Express mode"):
			// "Do you really want to warp there?": a sector marked to
			// avoid; the move asked for it.
			return keys("y")
		}
	case events.PromptMenu:
		switch {
		case strings.HasPrefix(line, "Stop in this sector"):
			return keys("\r") // no: keep going
		case strings.HasPrefix(line, "Option? (A,D,I,R"):
			s := fail(events.ReasonBlocked, "fighters stopped the ship")
			s.Done.Sector, s.Done.Path = events.Ptr(m.st.sector), m.path
			return s
		}
	case events.PromptPause:
		return keys("\r")
	case events.PromptCommand:
		if !m.asked {
			break
		}
		if m.st.sector == m.to {
			return m.arrived()
		}
		reason := events.ReasonStopped
		if m.path == nil && m.st.sector == 0 {
			reason = events.ReasonNoRoute
		}
		s := fail(reason, fmt.Sprintf("stopped in sector %d: %s", m.st.sector, said(t)))
		s.Done.Sector, s.Done.Path = events.Ptr(m.st.sector), m.path
		return s
	}
	return unexpected(t)
}

func (m *move) arrived() events.Step {
	s := ok()
	s.Done.Sector, s.Done.Path = events.Ptr(m.to), m.path
	return s
}

// plot asks the computer's course plotter for a course, and goes back
// to the prompt it started at.
type plot struct {
	st     *state
	to     int
	from   *int
	start  string // the prompt kind it started at
	asked  bool   // F was typed
	path   []int
	failed bool // the plotter gave no course
}

func (p *plot) Start() []string { return []string{events.PromptCommand, events.PromptComputer} }

func (p *plot) Step(t *events.Turn, evs []events.Semantic) events.Step {
	if t == nil {
		p.start = p.st.prompt.Kind
		if p.start == events.PromptCommand {
			return keys("c")
		}
		p.asked = true
		return keys("f")
	}
	for _, e := range evs {
		if c, ok := e.(*events.Course); ok && c.To == p.to {
			p.path = c.Path
		}
	}
	line := strings.TrimSpace(t.Prompt.Line)
	switch t.Prompt.Kind {
	case events.PromptComputer:
		if !p.asked {
			p.asked = true
			return keys("f")
		}
		if p.path == nil {
			p.failed = true
		}
		if p.start == events.PromptCommand {
			return keys("q")
		}
		return p.end(t)
	case events.PromptNumber:
		switch {
		case strings.HasPrefix(line, "What is the starting sector"):
			if p.from != nil {
				return keys(fmt.Sprint(*p.from, "\r"))
			}
			return keys("\r")
		case strings.HasPrefix(line, "What is the destination sector"):
			return keys(fmt.Sprint(p.to, "\r"))
		}
	case events.PromptCommand:
		if p.asked {
			return p.end(t)
		}
	}
	return unexpected(t)
}

func (p *plot) end(t *events.Turn) events.Step {
	if p.failed {
		return fail(events.ReasonNoRoute, "no course plotted")
	}
	s := ok()
	s.Done.Path = p.path
	return s
}
