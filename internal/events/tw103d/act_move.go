package tw103d

import (
	"fmt"
	"strings"

	"github.com/mrdon/twvault/internal/events"
)

// move warps to a sector: M, the sector at "To which Sector", then, for
// one not next door, the autopilot in express mode.
type move struct {
	st      *state
	to      int
	asked   bool  // the sector was typed
	path    []int // the autopilot's course
	noRoute bool  // the course plotter found none around the avoided sectors
	// transwarp answers yes when a ship with a TransWarp drive offers
	// to jump (the jump costs fuel ore); otherwise the autopilot warps.
	transwarp bool
	blind     bool // a transwarp jump was declined as blind
}

// clearAvoids is the course plotter's question when no route avoids the
// avoided sectors ("*** Error - No possible route from sector 1 to
// sector 500"). Yes would forget every avoided sector, including those
// where ships were destroyed: never the action's to answer.
const clearAvoids = "Reload Sector Transit Information and Clear Avoids?"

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
	if strings.HasPrefix(line, "All Systems Ready, shall we engage?") && m.transwarp {
		return keys("y") // the jump is locked on: go
	}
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
		case strings.HasPrefix(line, "Do you want to engage the TransWarp drive?"):
			if m.transwarp {
				return keys("y")
			}
			return keys("n")
		case strings.HasPrefix(line, "Do you want to make this jump blind?"):
			// No lock on the sector (it needs the player's fighters
			// there): a blind jump can land anywhere.
			m.blind = true
			return keys("n")
		case strings.HasPrefix(line, clearAvoids):
			m.noRoute = true
			return keys("n")
		case strings.HasPrefix(line, "Mined Sector: Do you wish to Avoid this sector"):
			// Mines went off as the ship arrived: have the course
			// plotter avoid the sector from now on.
			return keys("y")
		}
	case events.PromptMenu:
		switch {
		case strings.HasPrefix(line, "Stop in this sector"):
			return keys("\r") // no: keep going
		case strings.HasPrefix(line, hailPrompt):
			s := fail(events.ReasonBlocked, "a ship hails the ship")
			s.Done.Sector, s.Done.Path = events.Ptr(m.st.sector), m.path
			return s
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
		if m.blind {
			reason = events.ReasonRefused
		}
		if m.path == nil && m.st.sector == 0 || m.noRoute {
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
	case events.PromptYesNo:
		if strings.HasPrefix(line, clearAvoids) {
			p.failed = true
			return keys("n")
		}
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
