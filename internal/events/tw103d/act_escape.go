package tw103d

import (
	"strings"

	"github.com/mrdon/twvault/internal/events"
)

// escapeKeys are the ways out of each kind of prompt, tried in turn
// while the game asks the same thing again. They answer no, nothing or
// quit: never a key that spends turns, credits or cargo.
var escapeKeys = map[string][]string{
	events.PromptPause:      {"\r"},
	events.PromptYesNo:      {"n", "\r"},
	events.PromptNumber:     {"0\r", "q\r", "\r"}, // Enter last: it takes the default
	events.PromptText:       {"\r", "q\r"},
	events.PromptPortHaggle: {"0\r", "\r"},
	events.PromptPlanet:     {"l", "q"}, // L leaves a planet
	events.PromptMenu:       {"q", "\r", "0\r"},
	events.PromptComputer:   {"q"},
	events.PromptCIM:        {"q", "\r"},
	events.PromptStardock:   {"q"},
	events.PromptCorp:       {"q"},
	events.PromptCitadel:    {"l", "q"}, // L leaves the citadel; Q is its quasar cannon
	events.PromptUnknown:    {"\r", "q", "n", "0\r"},
}

// mustChoose are menus with no way back but a choice: a product (the
// count after it is answered 0), the explored sectors (a list, paged).
var mustChoose = map[string]string{
	"(1)Ore, (2)Org or (3)Equipment":                      "1",
	"Do you want to list your (E)xplored or (U)nexplored": "e",
}

// escapeSteps bounds the keys typed: a prompt that none of its keys
// leaves ends the action rather than loop.
const escapeSteps = 20

// escape gets back to the command prompt from any prompt but a fighter
// encounter or a ship's hail, whose ways out (retreat, attack, pay,
// surrender) cost something and are the player's to choose: there it
// ends blocked, typing nothing.
type escape struct {
	st    *state
	last  events.Prompt // the prompt the last keys were typed at
	try   int           // index into its keys
	steps int
}

func (e *escape) Start() []string { return nil } // any prompt

func (e *escape) Step(t *events.Turn, _ []events.Semantic) events.Step {
	p := e.st.prompt
	if t != nil {
		p = t.Prompt
	}
	switch {
	case p.Kind == events.PromptCommand:
		s := ok()
		s.Done.Sector = events.Ptr(e.st.sector)
		return s
	case strings.HasPrefix(strings.TrimSpace(p.Line), "Option? (A,D,I,R"),
		strings.HasPrefix(strings.TrimSpace(p.Line), "Option? (A,I,R,?)"): // a planet's fighters
		// blocked, as a move stopped there is: the caller answers the
		// encounter as it would any other, rather than give up on an
		// action that never started.
		s := fail(events.ReasonBlocked, "stopped by fighters: retreat, attack or pay_toll")
		s.Done.Sector = events.Ptr(e.st.sector)
		return s
	case strings.HasPrefix(strings.TrimSpace(p.Line), hailPrompt):
		s := fail(events.ReasonBlocked, "a ship hails: retreat, attack or surrender")
		s.Done.Sector = events.Ptr(e.st.sector)
		return s
	case e.steps >= escapeSteps:
		return fail(events.ReasonUnexpected, "no way out of "+p.Kind+" prompt "+strings.TrimSpace(p.Line))
	}
	ks := escapeKeys[p.Kind]
	// Menus that take only their choices: the harmless one, then out.
	for prefix, k := range mustChoose {
		line := strings.TrimSpace(p.Line)
		switch {
		case !strings.HasPrefix(line, prefix):
		case strings.HasSuffix(line, " "+strings.ToUpper(k)):
			ks = []string{"\r"} // the choice echoed, waiting for Enter
		default:
			ks = []string{k}
		}
	}
	if len(ks) == 0 {
		ks = escapeKeys[events.PromptUnknown]
	}
	if e.steps > 0 && p == e.last {
		e.try++ // the game asked again: that key did not leave
	} else {
		e.try = 0
	}
	e.last = p
	e.steps++
	return keys(ks[e.try%len(ks)])
}
