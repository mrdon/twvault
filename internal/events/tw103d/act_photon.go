package tw103d

import (
	"fmt"
	"strings"

	"github.com/mrdon/twvault/internal/events"
)

// photon fires a Photon Missile from the computer (C, P) into a sector
// next door: its fighters and mines are out of action for the game's
// photon wave, a few seconds, so the player moves in straight after.
// Only Missile Frigates and Imperial StarShips carry them (registered
// games, with the sysop's photon wave above 0).
type photon struct {
	st       *state
	sector   int
	asked    bool // the sector was typed
	quitting bool // leaving the computer
	why      string
	fired    *events.Notice
}

func (p *photon) Start() []string { return []string{events.PromptCommand, events.PromptComputer} }

func (p *photon) Step(t *events.Turn, evs []events.Semantic) events.Step {
	if t == nil {
		if p.st.prompt.Kind == events.PromptComputer {
			return keys("p")
		}
		return keys("c")
	}
	if n := noticeOf(evs, "photon_fired"); n != nil {
		p.fired = n
	}
	line := strings.TrimSpace(t.Prompt.Line)
	switch t.Prompt.Kind {
	case events.PromptComputer:
		if p.quitting || p.fired != nil {
			p.quitting = true
			return keys("q")
		}
		if !p.asked && strings.Contains(t.Text, "<Computer activated>") {
			return keys("p")
		}
		// "You do not have any Photon Missiles!", or the launch
		// declined: nothing more to try.
		p.quitting, p.why = true, said(t)
		return keys("q")
	case events.PromptYesNo:
		// "You have 1 Photon Missiles left." "Do you wish to launch one ?"
		if strings.HasPrefix(line, "Do you wish to launch one") && !p.asked {
			return keys("y")
		}
	case events.PromptNumber:
		if strings.HasPrefix(line, "Launch a Photon Missile into which sector") {
			if p.asked {
				// "That is not an adjacent sector", asked again.
				p.quitting, p.why = true, said(t)
				return keys("q\r") // a typed field: Q alone waits for Enter
			}
			p.asked = true
			return keys(fmt.Sprint(p.sector, "\r"))
		}
	case events.PromptPause:
		return keys("\r")
	case events.PromptCommand:
		if p.fired == nil {
			return fail(events.ReasonRefused, "no photon missile launched: "+p.why)
		}
		s := ok()
		s.Done.Sector = events.Ptr(p.sector)
		return s
	}
	return unexpected(t)
}
