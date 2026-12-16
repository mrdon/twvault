package tw103d

import (
	"fmt"
	"strings"

	"github.com/mrdon/twvault/internal/events"
)

// shipNameMax is what the ship's name takes: "(30 letters)".
const shipNameMax = 30

// login answers the game's questions from the title screens to the
// command prompt: the news pages, and for a new trader the name (the
// BBS's, or an alias) and the ship's.
type login struct {
	st    *state
	ship  string
	alias string
	// Each name is typed once: asked again, the game refused it ("Sorry,
	// you cannot use the name VIPER, its already in use.").
	aliasTyped, shipTyped bool
}

func newLogin(st *state, ship, alias string) (events.Actor, error) {
	l := &login{st: st, ship: "Merchant"}
	for _, f := range []struct {
		val  string
		dst  *string
		name string
	}{{ship, &l.ship, "ship"}, {alias, &l.alias, "alias"}} {
		if strings.TrimSpace(f.val) == "" {
			continue
		}
		v, err := mailLine(f.val)
		if err != nil {
			return nil, fmt.Errorf("%s: %v", f.name, err)
		}
		if len(v) > shipNameMax {
			return nil, fmt.Errorf("%s is %d characters; the game takes %d", f.name, len(v), shipNameMax)
		}
		*f.dst = v
	}
	return l, nil
}

func (l *login) Start() []string { return nil } // the title screens' pauses, or anywhere after

func (l *login) Step(t *events.Turn, evs []events.Semantic) events.Step {
	if n := noticeOf(evs, "locked_out"); n != nil {
		// Destroyed earlier today: the game keeps the trader out and
		// exits. Not a failure of the login, a day to sit out.
		return fail(events.ReasonLockedOut, n.Text)
	}
	p := l.st.prompt
	if t != nil {
		p = t.Prompt
	}
	line := strings.TrimSpace(p.Line)
	switch p.Kind {
	case events.PromptCommand:
		s := ok()
		s.Done.Sector = events.Ptr(l.st.sector)
		return s
	case events.PromptPlanet:
		// A trader who remained overnight in a citadel wakes on its
		// planet, after its display.
		s := ok()
		s.Done.Sector = events.Ptr(l.st.sector)
		if p := l.st.planet; p != nil {
			s.Done.Sector, s.Done.Planet = events.Ptr(p.Sector), events.Ptr(p.Number)
		}
		return s
	case events.PromptPause:
		return keys("\r")
	case events.PromptMenu:
		switch {
		case strings.HasPrefix(line, "Option? (A,D,I,R"), strings.HasPrefix(line, hailPrompt):
			// Fighters stopped the ship where it was left: the encounter
			// is the caller's to settle.
			s := ok()
			s.Done.Sector = events.Ptr(l.st.sector)
			return s
		case strings.HasPrefix(line, "Use (N)ew Name or (B)BS Name"):
			if l.alias != "" {
				return keys("n")
			}
			return keys("b")
		}
	case events.PromptText:
		switch {
		case strings.HasPrefix(line, "What do you want to name your ship?"):
			if l.shipTyped {
				return fail(events.ReasonRefused, said(t))
			}
			l.shipTyped = true
			return keys(l.ship + "\r")
		case strings.Contains(strings.ToLower(line), "alias") && l.alias != "":
			if l.aliasTyped {
				return fail(events.ReasonRefused, said(t))
			}
			l.aliasTyped = true
			return keys(l.alias + "\r")
		}
	case events.PromptYesNo:
		// "Hauler is what you want?", "Viper is what you want? (Y/N)":
		// the name just typed.
		if strings.Contains(line, " is what you want?") {
			return keys("y")
		}
		// After the ship was destroyed the game avoids the sector where
		// it happened; it asks at the next login whether to forget
		// that. Keep them, the game's default.
		if strings.HasPrefix(line, "Do you wish to clear these avoids?") {
			return keys("n")
		}
	}
	return unexpected(&events.Turn{Prompt: p})
}
