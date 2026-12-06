package tw103d

import (
	"strings"

	"github.com/mrdon/twvault/internal/events"
)

// Evicting the traders asleep in a citadel (1.03d registered, measured
// December 2026): anyone landed on the planet may enter its citadel
// (C), where "Other Traders Here" lists the sleeping ships, and V
// ("Are you sure you want to force the other ships to blast off?",
// yes) blasts them off into the sector, where they can be attacked.
// Landing needs no claim; from level 2 the planet's fighters must be
// destroyed first.

func init() {
	moreActions["evict"] = func(st *state, _ []byte) (events.Actor, error) { return &evict{st: st}, nil }
}

// evict blasts the ships asleep in the citadel off the planet; it ends
// at the planet prompt.
type evict struct {
	st      *state
	asked   bool // V typed
	empty   bool // the citadel showed no other traders
	evicted bool // an evicted notice came
	why     string
}

func (e *evict) Start() []string {
	return []string{events.PromptPlanet, events.PromptCitadel}
}

func (e *evict) Step(t *events.Turn, evs []events.Semantic) events.Step {
	if t == nil {
		if e.st.prompt.Kind == events.PromptCitadel {
			e.asked = true
			return keys("v")
		}
		return keys("c")
	}
	if noticeOf(evs, "evicted") != nil {
		e.evicted = true
	}
	line := strings.TrimSpace(t.Prompt.Line)
	switch t.Prompt.Kind {
	case events.PromptCitadel:
		switch {
		case !e.asked && !e.empty && strings.Contains(t.Text, "Other Traders Here"):
			e.asked = true
			return keys("v")
		case !e.asked:
			// "There are no other Traders in the Citadel": nobody to evict.
			e.empty = true
		case !e.evicted && e.why == "":
			e.why = firstSaid(t)
		}
		return keys("l") // out of the citadel
	case events.PromptYesNo:
		if strings.HasPrefix(line, "Are you sure you want to force the other ships") {
			return keys("y")
		}
		return keys("n")
	case events.PromptPause:
		return keys("\r")
	case events.PromptPlanet:
		switch {
		case e.evicted:
			return ok()
		case e.empty:
			return fail(events.ReasonNoTarget, "no other traders in the citadel")
		case !e.asked:
			// C offered to build a citadel, or the game refused it.
			return fail(events.ReasonRefused, "no citadel on this planet")
		}
		if e.why == "" {
			e.why = "nobody blasted off"
		}
		return fail(events.ReasonNoTarget, e.why)
	}
	return unexpected(t)
}
