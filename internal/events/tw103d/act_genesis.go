package tw103d

import (
	"fmt"
	"slices"
	"strings"

	"github.com/mrdon/twvault/internal/events"
)

// planetNameMax is the name field's width: "[---...---]", 39 dashes.
const planetNameMax = 39

// genesis launches a Genesis torpedo (U) and names the planet it makes.
type genesis struct {
	st       *state
	name     string
	corp     bool // a corporation's member: make it the corp's
	launched bool
	named    bool
	made     *events.Notice
}

func newGenesis(st *state, name string, corp bool) (events.Actor, error) {
	n, err := mailLine(name)
	switch {
	case err != nil:
		return nil, fmt.Errorf("genesis needs name: %v", err)
	case len(n) > planetNameMax:
		return nil, fmt.Errorf("name is %d characters; the game takes %d", len(n), planetNameMax)
	}
	return &genesis{st: st, name: n, corp: corp}, nil
}

func (g *genesis) Start() []string { return []string{events.PromptCommand} }

func (g *genesis) Step(t *events.Turn, evs []events.Semantic) events.Step {
	if t == nil {
		return keys("u")
	}
	if n := noticeOf(evs, "planet_created"); n != nil {
		g.made = n
	}
	line := strings.TrimSpace(t.Prompt.Line)
	// The name field, "[-----]": the game draws it after the prompt, so
	// the line may not say text yet.
	if strings.HasPrefix(line, "[-") && g.launched && !g.named {
		g.named = true
		return keys(g.name + "\r")
	}
	if strings.HasPrefix(line, corpAsk) && g.named {
		return keys(whose(g.corp))
	}
	switch t.Prompt.Kind {
	case events.PromptYesNo:
		if strings.HasPrefix(line, "Do you wish to launch one") && !g.launched {
			g.launched = true
			return keys("y")
		}
	case events.PromptPause:
		return keys("\r")
	case events.PromptCommand:
		if g.made == nil {
			// "You do not have any Genesis Torpedoes!", and the like.
			return fail(events.ReasonRefused, said(t))
		}
		// The sector display is stale until looked at again: land
		// would think there is no planet here.
		if v := g.st.view; v != nil && v.Sector == g.st.sector {
			nv := *v // the decoder's own: a copy
			nv.Planets = append(slices.Clone(v.Planets), events.Planet{Name: g.made.Planet})
			g.st.view = &nv
		}
		s := ok()
		s.Done.Sector = events.Ptr(g.st.sector)
		return s
	}
	return unexpected(t)
}

// claim takes ownership of the planet landed on (O): one left by a
// trader who was destroyed, or anyone's the player can land on.
type claim struct {
	st      *state
	corp    bool // a member of a corporation: claim it for the corp
	claimed bool
}

// corpAsk starts the question a corporation's member is asked about a
// planet claimed ("(C)orporate or (P)ersonal planet?") or just made
// ("(C)orporate planet or (P)ersonal planet?").
const corpAsk = "Should this be a (C)orporate"

// whose answers corpAsk.
func whose(corp bool) string {
	if corp {
		return "c"
	}
	return "p"
}

func (c *claim) Start() []string { return []string{events.PromptPlanet} }

func (c *claim) Step(t *events.Turn, evs []events.Semantic) events.Step {
	switch {
	case t == nil:
		return keys("o")
	case t.Prompt.Kind == events.PromptPause:
		return keys("\r")
	case strings.HasPrefix(strings.TrimSpace(t.Prompt.Line), corpAsk):
		return keys(whose(c.corp))
	case t.Prompt.Kind != events.PromptPlanet:
		return unexpected(t)
	case noticeOf(evs, "planet_claimed") == nil:
		return fail(events.ReasonRefused, said(t))
	}
	return ok()
}
