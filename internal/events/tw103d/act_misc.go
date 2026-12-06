package tw103d

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/mrdon/twvault/internal/events"
)

// land lands on the sector's planet: L. On Terra the game asks about
// colonists at once (a menu), which counts as landed.
type land struct {
	st     *state
	planet *int
	name   string // the planet to pick by name, when its number isn't known
	picked bool
}

func (l *land) Start() []string { return []string{events.PromptCommand} }

func (l *land) Step(t *events.Turn, evs []events.Semantic) events.Step {
	if t == nil {
		if v := l.st.view; v != nil && v.Sector == l.st.sector && len(v.Planets) == 0 {
			return fail(events.ReasonNoPlanet, "no planet in this sector")
		}
		return keys("l")
	}
	line := strings.TrimSpace(t.Prompt.Line)
	switch t.Prompt.Kind {
	case events.PromptPlanet:
		s := ok()
		for _, e := range evs {
			if p, isPlanet := e.(*events.PlanetInfo); isPlanet {
				s.Done.Planet = events.Ptr(p.Number)
			}
		}
		return s
	case events.PromptMenu:
		if strings.Contains(line, "Colonists") {
			return ok() // Terra
		}
		if atPlanetGuard(l.st) {
			// From level 2 up a planet's fighters stop the landing:
			// the caller attacks them or retreats.
			s := fail(events.ReasonBlocked, "the planet's fighters stop the landing")
			s.Done.Sector = events.Ptr(l.st.sector)
			return s
		}
	case events.PromptNumber:
		// The game lists the planets and asks which: when there are
		// several, and sometimes for one (Terra, seen at Sol).
		if l.picked {
			break
		}
		l.picked = true
		if l.planet != nil {
			return keys(fmt.Sprint(*l.planet, "\r"))
		}
		ns := registryRe.FindAllStringSubmatch(t.Text, -1)
		if l.name != "" {
			// A planet just made has a name but no number yet; two
			// players' planets can share a sector.
			for _, n := range ns {
				if strings.TrimSpace(n[2]) == l.name {
					return keys(n[1] + "\r")
				}
			}
		}
		if len(ns) == 1 {
			return keys(ns[0][1] + "\r")
		}
		return fail(events.ReasonUnexpected, "several planets here: give planet")
	case events.PromptPause:
		return keys("\r")
	case events.PromptCommand:
		return fail(events.ReasonNoPlanet, said(t))
	}
	return unexpected(t)
}

// registryRe finds the planets the game lists to land on: "    <  1>
// Terra", the name ending at the citadel column's gap. Blanks only, not
// \s: a row's trailing gap must not run into the next row, which would
// then not start a line.
var registryRe = regexp.MustCompile(`(?m)^[ \t]*<[ \t]*(\d+)>[ \t](.*?)(?:[ \t]{2,}|[ \t]*$)`)

// deploy leaves fighters (F) or mines (H) in the sector.
type deploy struct {
	st    *state
	item  string
	count int
	mode  string
}

var modeKeys = map[string]string{"defensive": "d", "offensive": "o", "toll": "t"}

func newDeploy(st *state, item string, count *int, mode string) (events.Actor, error) {
	if item != "fighters" && item != "mines" {
		return nil, fmt.Errorf("deploy item %q is not fighters or mines", item)
	}
	if count == nil || *count < 0 {
		return nil, fmt.Errorf("deploy needs a count")
	}
	if mode == "" {
		mode = "defensive"
	}
	if _, ok := modeKeys[mode]; !ok || (item == "mines" && mode != "defensive") {
		return nil, fmt.Errorf("deploy mode %q does not fit %s", mode, item)
	}
	return &deploy{st: st, item: item, count: *count, mode: mode}, nil
}

func (d *deploy) Start() []string { return []string{events.PromptCommand} }

func (d *deploy) Step(t *events.Turn, evs []events.Semantic) events.Step {
	if t == nil {
		if d.item == "mines" {
			return keys("h")
		}
		return keys("f")
	}
	line := strings.TrimSpace(t.Prompt.Line)
	switch t.Prompt.Kind {
	case events.PromptNumber:
		if strings.Contains(line, "defending this sector") {
			n := d.count
			// More than the ship has would be asked again.
			for _, e := range evs {
				if c, ok := e.(*events.Confirm); ok && c.Max != nil {
					n = min(n, *c.Max)
				}
			}
			return keys(fmt.Sprint(n, "\r"))
		}
	case events.PromptMenu:
		if strings.HasPrefix(line, "Should they be (D)efensive") {
			return keys(modeKeys[d.mode])
		}
	case events.PromptPause:
		return keys("\r")
	case events.PromptCommand:
		for _, e := range evs {
			if _, isDeploy := e.(*events.Deploy); isDeploy {
				return ok()
			}
		}
		// Fighters in Federation space: 1.03d skips the mode question
		// and the Intrepid shoots them down; the last line said is only
		// the end of its story.
		if noticeOf(evs, "fed_attacked") != nil {
			return fail(events.ReasonRefused, "fighters are not allowed in Federation space; the Federation destroyed them")
		}
		return fail(events.ReasonRefused, said(t))
	}
	return unexpected(t)
}

// payToll pays the toll fighters ask at the encounter prompt: P, then
// Y.
type payToll struct {
	st    *state
	asked bool
	paid  bool // the game said so: on a course, a turn before the command prompt
}

func (p *payToll) Start() []string { return []string{events.PromptMenu} }

func (p *payToll) Step(t *events.Turn, evs []events.Semantic) events.Step {
	if t == nil {
		if !atStandoff(p.st) {
			return fail(events.ReasonUnexpected, "not stopped by fighters")
		}
		return keys("p")
	}
	if noticeOf(evs, "toll_paid") != nil {
		p.paid = true
	}
	switch t.Prompt.Kind {
	case events.PromptYesNo:
		if strings.HasPrefix(strings.TrimSpace(t.Prompt.Line), "Do you want to pay it") && !p.asked {
			p.asked = true
			return keys("y")
		}
	case events.PromptMenu:
		if p.asked && autopilotAsks(t) {
			return keys("y") // paid on a course: stop here
		}
		if p.asked && atHail(p.st) {
			// Paid, and a Ferrengi in the sector hails (measured
			// December 2026): stopped again, as a move is.
			return hailed(p.st)
		}
		if atStandoff(p.st) {
			if p.asked {
				return fail(events.ReasonCredits, said(t))
			}
			return fail(events.ReasonRefused, "these fighters take no toll")
		}
	case events.PromptPause:
		return keys("\r")
	case events.PromptCommand:
		if p.paid {
			s := ok()
			s.Done.Sector = events.Ptr(p.st.sector)
			return s
		}
		return fail(events.ReasonCredits, said(t))
	}
	return unexpected(t)
}
