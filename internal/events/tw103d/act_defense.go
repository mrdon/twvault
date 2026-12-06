package tw103d

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/mrdon/twvault/internal/events"
)

// A citadel's defences, measured on the emulator in December 2026
// (registered 1.03d). M sets the military reaction (level 2 up: the
// percent of the planet's fighters that attack a lander before it
// may fight them), Q then A or S the quasar cannon's atmospheric and
// sector levels (level 3 up: the percent of the planet's fuel ore fired
// at a lander and at a ship in the sector), each asked "What level do
// you want (0-100) ?" (out of range is asked again; nothing typed
// keeps it). Below the level the game says "This Citadel does not have
// a Combat Control Computer" or "... a Quasar Cannon". G moves ship
// shields to (T) or from (F) the planetary shields, ten ship shields to
// one, asked in tens.

func init() {
	moreActions["planet_defense"] = newPlanetDefense
	moreActions["planet_shields"] = newPlanetShields
}

// setting is one defence level to set: the keys that ask for it.
type setting struct {
	keys  string // "m", or "q" then the cannon's control type
	ctl   string // "a" or "s" for the cannon
	level int
}

func newPlanetDefense(st *state, line []byte) (events.Actor, error) {
	var args struct {
		Military *int `json:"military"`
		Atmos    *int `json:"atmos"`
		Sector   *int `json:"sector"`
	}
	if err := json.Unmarshal(line, &args); err != nil {
		return nil, fmt.Errorf("bad arguments: %v", err)
	}
	pd := &planetDefense{st: st}
	for _, s := range []struct {
		v        *int
		name     string
		keys, ct string
	}{{args.Military, "military", "m", ""}, {args.Atmos, "atmos", "q", "a"}, {args.Sector, "sector", "q", "s"}} {
		if s.v == nil {
			continue
		}
		if *s.v < 0 || *s.v > 100 {
			return nil, fmt.Errorf("planet_defense %s: want 0 to 100", s.name)
		}
		pd.todo = append(pd.todo, setting{keys: s.keys, ctl: s.ct, level: *s.v})
	}
	if len(pd.todo) == 0 {
		return nil, errors.New("planet_defense needs military, atmos or sector")
	}
	return pd, nil
}

// planetDefense sets the citadel's military reaction and quasar cannon
// levels, then leaves the citadel and shows the planet again (D, no
// turns) so a planet event carries the new levels; it ends at the
// planet prompt.
type planetDefense struct {
	st      *state
	todo    []setting
	asked   bool // the current setting's key typed
	typed   bool // its level typed
	left    bool // L typed
	shown   bool // D typed
	why     string
	entered bool
}

func (pd *planetDefense) Start() []string {
	return []string{events.PromptPlanet, events.PromptCitadel}
}

func (pd *planetDefense) next() events.Step {
	if len(pd.todo) == 0 || pd.why != "" {
		pd.left = true
		return keys("l")
	}
	pd.asked, pd.typed = true, false
	return keys(pd.todo[0].keys)
}

func (pd *planetDefense) Step(t *events.Turn, _ []events.Semantic) events.Step {
	if t == nil {
		if pd.st.prompt.Kind == events.PromptCitadel {
			pd.entered = true
			return pd.next()
		}
		return keys("c")
	}
	line := strings.TrimSpace(t.Prompt.Line)
	switch t.Prompt.Kind {
	case events.PromptCitadel:
		if !pd.entered {
			pd.entered = true
			return pd.next()
		}
		if pd.asked {
			if strings.Contains(t.Text, "This Citadel does not have") {
				pd.why = firstSaid(t)
			} else if pd.typed {
				pd.todo = pd.todo[1:]
			} else {
				pd.why = "not asked for a level: " + said(t)
			}
			pd.asked = false
		}
		return pd.next()
	case events.PromptMenu:
		if strings.HasPrefix(line, "Qcannon Control Type") && pd.asked && len(pd.todo) > 0 {
			return keys(pd.todo[0].ctl)
		}
	case events.PromptNumber:
		if strings.HasPrefix(line, "What level do you want") && pd.asked && len(pd.todo) > 0 && !pd.typed {
			pd.typed = true
			return keys(strconv.Itoa(pd.todo[0].level) + "\r")
		}
	case events.PromptYesNo:
		if strings.HasPrefix(line, "Do you wish to construct") {
			pd.why = "no citadel on this planet"
			return keys("n")
		}
	case events.PromptPause:
		return keys("\r")
	case events.PromptPlanet:
		switch {
		case pd.why != "":
			return fail(events.ReasonRefused, pd.why)
		case !pd.entered:
			return fail(events.ReasonRefused, said(t)) // "Be patient, ..."
		case pd.left && !pd.shown:
			pd.shown = true
			return keys("d")
		case pd.shown:
			return ok()
		}
	}
	return unexpected(t)
}

func newPlanetShields(st *state, line []byte) (events.Actor, error) {
	var args struct {
		Take  json.RawMessage `json:"take"`
		Leave json.RawMessage `json:"leave"`
	}
	if err := json.Unmarshal(line, &args); err != nil {
		return nil, fmt.Errorf("bad arguments: %v", err)
	}
	ps := &planetShields{st: st}
	raw := args.Leave
	switch {
	case len(args.Take) > 0 && len(args.Leave) > 0:
		return nil, errors.New("planet_shields takes take or leave, not both")
	case len(args.Take) > 0:
		ps.take, raw = true, args.Take
	case len(args.Leave) == 0:
		return nil, errors.New("planet_shields needs take or leave")
	}
	n, err := number(raw, "planetary shields", true)
	if err != nil || n == 0 {
		return nil, errors.New("planet_shields: want planetary shields above 0, or \"max\"")
	}
	ps.n = n
	return ps, nil
}

// planetShields moves shields between the ship and the planet's
// shield system (G in the citadel), in planetary shields of ten ship
// shields each; then leaves the citadel and shows the planet again. It
// ends at the planet prompt.
type planetShields struct {
	st      *state
	take    bool
	n       amount
	entered bool
	asked   bool // G typed
	typed   bool // the count typed
	moved   bool
	left    bool
	shown   bool
	why     string
}

func (ps *planetShields) Start() []string {
	return []string{events.PromptPlanet, events.PromptCitadel}
}

// "You have 2000 shields, and the Shield System has 0"
var shieldAskRe = regexp.MustCompile(`You have (\d+) shields, and the Shield System has (\d+)`)

func (ps *planetShields) Step(t *events.Turn, _ []events.Semantic) events.Step {
	if t == nil {
		if ps.st.prompt.Kind == events.PromptCitadel {
			ps.entered, ps.asked = true, true
			return keys("g")
		}
		return keys("c")
	}
	line := strings.TrimSpace(t.Prompt.Line)
	switch t.Prompt.Kind {
	case events.PromptCitadel:
		switch {
		case !ps.entered:
			ps.entered, ps.asked = true, true
			return keys("g")
		case ps.typed && !ps.left:
			// "You have 1500 shields, and the Planetary Shielding
			// System has 50", or why not: "You don't have the shields,
			// you only have 200 tens of shields", "Your ship is
			// structurally limited to 400 shield points."
			if strings.Contains(t.Text, "and the Planetary Shielding System has") {
				ps.moved = true
			} else {
				ps.why = firstSaid(t)
			}
		case !ps.left && ps.why == "":
			ps.why = "not asked how many: " + said(t)
		}
		ps.left = true
		return keys("l")
	case events.PromptMenu:
		if strings.HasPrefix(line, "Transfer To or From the Planetary Shield System") && ps.asked {
			if ps.take {
				return keys("f")
			}
			return keys("t")
		}
	case events.PromptNumber:
		if strings.HasPrefix(line, "How many shields") && !ps.typed {
			ps.typed = true
			return keys(ps.count(t.Text) + "\r")
		}
	case events.PromptYesNo:
		if strings.HasPrefix(line, "Do you wish to construct") {
			ps.why = "no citadel on this planet"
			return keys("n")
		}
	case events.PromptPause:
		return keys("\r")
	case events.PromptPlanet:
		switch {
		case ps.why != "":
			return fail(events.ReasonRefused, ps.why)
		case !ps.entered:
			return fail(events.ReasonRefused, said(t)) // "Be patient, ..."
		case ps.left && !ps.shown:
			ps.shown = true
			return keys("d")
		case ps.shown && ps.moved:
			return ok()
		}
	}
	return unexpected(t)
}

// count is the planetary shields to type: "max" is every ten aboard to
// leave, or the whole system to take.
func (ps *planetShields) count(text string) string {
	if ps.n != most {
		return strconv.Itoa(int(ps.n))
	}
	m := shieldAskRe.FindStringSubmatch(text)
	if m == nil {
		return "0"
	}
	if ps.take {
		return m[2]
	}
	ship, _ := strconv.Atoi(m[1])
	return strconv.Itoa(ship / 10)
}
