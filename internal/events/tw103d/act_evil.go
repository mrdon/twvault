package tw103d

import (
	"strings"

	"github.com/mrdon/twvault/internal/events"
)

// The evil path's actions: dumping cargo (colonists cost alignment) and
// blowing up the planet the ship has landed on (a planet bust: a
// Genesis torpedo's planet destroyed again gains experience).

// jettison dumps all cargo (J, yes).
type jettison struct {
	asked bool
}

func (*jettison) Start() []string { return []string{events.PromptCommand} }

func (j *jettison) Step(t *events.Turn, evs []events.Semantic) events.Step {
	if t == nil {
		return keys("j")
	}
	line := strings.TrimSpace(t.Prompt.Line)
	switch t.Prompt.Kind {
	case events.PromptYesNo:
		if strings.HasPrefix(line, "Are you sure you want to jettison") && !j.asked {
			j.asked = true
			return keys("y")
		}
	case events.PromptCommand:
		if !j.asked {
			// "The Federation does not allow cargo dumping in FedSpace
			// (No Littering!)."
			return fail(events.ReasonRefused, said(t))
		}
		// The day's later jettisons print nothing: back at the command
		// prompt after yes, the cargo is gone.
		return ok()
	}
	return unexpected(t)
}

// destroyPlanet sets Atomic Detonators on the planet landed on (Z, D,
// yes) and leaves before it goes.
type destroyPlanet struct {
	asked, armed, quit bool
	gone               bool
}

func (*destroyPlanet) Start() []string { return []string{events.PromptPlanet} }

func (d *destroyPlanet) Step(t *events.Turn, evs []events.Semantic) events.Step {
	if t == nil {
		return keys("z")
	}
	if noticeOf(evs, "planet_destroyed") != nil {
		d.gone = true
	}
	line := strings.TrimSpace(t.Prompt.Line)
	switch t.Prompt.Kind {
	case events.PromptMenu:
		if strings.HasPrefix(line, "Planetary Attack Command") {
			if !d.asked {
				d.asked = true
				return keys("d")
			}
			// Back at the attack menu after D: no detonators aboard.
			d.quit = true
			return keys("q")
		}
	case events.PromptYesNo:
		if strings.HasPrefix(line, "<DANGER> Are you sure") && !d.armed {
			d.armed = true
			return keys("y")
		}
	case events.PromptPause:
		return keys("\r")
	case events.PromptPlanet:
		return fail(events.ReasonRefused, said(t))
	case events.PromptCommand:
		if d.gone {
			return ok()
		}
		return fail(events.ReasonRefused, said(t))
	}
	return unexpected(t)
}
