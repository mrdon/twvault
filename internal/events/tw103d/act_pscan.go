package tw103d

import (
	"strings"

	"github.com/mrdon/twvault/internal/events"
)

// planetScan reads the sector's planets with a planet scanner: L lists
// them with their citadels, fighters and cannons (a planet_scan event),
// and Q at "Land on which planet <Q to abort> ?" lands nowhere. Without
// a scanner the game lands at once on a lone planet, into its cannon,
// so nothing is typed unless the ship is known to carry one.
type planetScan struct {
	st      *state
	aborted bool
}

func (p *planetScan) Start() []string { return []string{events.PromptCommand} }

func (p *planetScan) Step(t *events.Turn, evs []events.Semantic) events.Step {
	if t == nil {
		if !p.st.planetScanner {
			return fail(events.ReasonRefused, "no planet scanner")
		}
		if v := p.st.view; v != nil && v.Sector == p.st.sector && len(v.Planets) == 0 {
			return fail(events.ReasonNoPlanet, "no planet in this sector")
		}
		return keys("l")
	}
	switch t.Prompt.Kind {
	case events.PromptNumber:
		if !p.aborted && strings.HasPrefix(strings.TrimSpace(t.Prompt.Line), "Land on which planet") {
			p.aborted = true
			return keys("q\r") // a typed field: Q alone waits for Enter
		}
	case events.PromptCommand:
		if p.aborted {
			return ok()
		}
		return fail(events.ReasonNoPlanet, said(t))
	case events.PromptPause:
		return keys("\r")
	}
	return unexpected(t)
}
