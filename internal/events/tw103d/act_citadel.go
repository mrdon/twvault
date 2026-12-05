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

// Citadels, the Federal commission and their actions (1.03d
// registered), measured on the emulator in December 2026: C at the
// planet prompt builds the first level (500,000 colonists, 300 fuel ore,
// 200 organics, 250 equipment, 4 days) or enters the citadel, where U
// builds the next level (2: a combat control computer, 1,000,000
// colonists, 200/50/250, 4 days; 3: a quasar cannon, 2,000,000
// colonists, 500/250/500, 5 days; 4: a planetary TransWarp drive,
// 3,000,000 colonists, 1,000/1,200/1,000, 10 days; 5, the last: a
// planetary shield, 3,000,000 colonists, 300/400/1,000, 5 days) and T
// moves credits to (T) or from (F) its treasury, which pays 4% a night.

// moreActions are actions made in their own files, so the version's
// action list in actions.go needn't grow for each.
var moreActions = map[string]func(st *state, line []byte) (events.Actor, error){
	"build_citadel": func(st *state, _ []byte) (events.Actor, error) { return &buildCitadel{st: st}, nil },
	"treasury":      newTreasuryAction,
	"commission":    func(st *state, _ []byte) (events.Actor, error) { return &commission{st: st}, nil },
	"planet_warp":   newPlanetWarp,
	"remain":        newRemain,
}

// buildCitadel builds a planet's citadel, or its next level, with what
// is on the planet; it ends at the planet prompt.
type buildCitadel struct {
	st       *state
	upgrade  bool   // U typed in the citadel
	answered bool   // yes typed to the construction question
	begun    bool   // a citadel_building notice came
	why      string // the game's words when nothing was begun
}

func (b *buildCitadel) Start() []string {
	return []string{events.PromptPlanet, events.PromptCitadel}
}

func (b *buildCitadel) Step(t *events.Turn, evs []events.Semantic) events.Step {
	if t == nil {
		if b.st.prompt.Kind == events.PromptCitadel {
			b.upgrade = true
			return keys("u")
		}
		return keys("c")
	}
	if noticeOf(evs, "citadel_building") != nil {
		b.begun = true
	}
	if b.answered && b.why == "" && !b.begun {
		b.why = needs(t.Text)
	}
	line := strings.TrimSpace(t.Prompt.Line)
	switch t.Prompt.Kind {
	case events.PromptYesNo:
		if strings.HasPrefix(line, "Do you wish to construct") && !b.answered {
			b.answered = true
			return keys("y")
		}
	case events.PromptCitadel:
		switch {
		case !b.answered && !b.upgrade:
			b.upgrade = true
			return keys("u")
		case !b.answered && b.why == "":
			// U asked nothing: "You may not upgrade while the Combat
			// Control Computer is being built."
			b.why = firstSaid(t)
		}
		return keys("l") // out of the citadel
	case events.PromptPause:
		return keys("\r")
	case events.PromptPlanet:
		switch {
		case b.begun:
			return ok()
		case b.why != "":
		case !b.answered:
			// "Be patient, your Citadel is not yet finished"
			return fail(events.ReasonRefused, said(t))
		}
		return fail(events.ReasonRefused, b.why)
	}
	return unexpected(t)
}

// firstSaid is the first line the game printed after echoing the key.
func firstSaid(t *events.Turn) string {
	ls := strings.Split(t.Text, "\n")
	for _, l := range ls[min(1, len(ls)):] {
		if l = strings.TrimSpace(l); l != "" {
			return l
		}
	}
	return ""
}

// needs is what the game says is missing: "You need 250 units of
// Equipment to build a citadel." lines, joined.
func needs(text string) string {
	var out []string
	for _, l := range strings.Split(text, "\n") {
		if l = strings.TrimSpace(l); strings.HasPrefix(l, "You need ") {
			out = append(out, l)
		}
	}
	return strings.Join(out, " ")
}

// treasury moves credits into or out of the citadel's treasury from
// the planet or citadel prompt; it ends at the planet prompt.
type treasury struct {
	st      *state
	to      bool // a deposit
	n       amount
	entered bool // C typed at the planet prompt
	chose   bool // T or F typed
	typed   bool // the amount typed
	moved   bool
	why     string
}

func newTreasuryAction(st *state, line []byte) (events.Actor, error) {
	var args struct {
		Deposit  json.RawMessage `json:"deposit"`
		Withdraw json.RawMessage `json:"withdraw"`
	}
	if err := json.Unmarshal(line, &args); err != nil {
		return nil, fmt.Errorf("bad arguments: %v", err)
	}
	tr := &treasury{st: st}
	var raw json.RawMessage
	switch {
	case len(args.Deposit) > 0 && len(args.Withdraw) > 0:
		return nil, errors.New("treasury takes deposit or withdraw, not both")
	case len(args.Deposit) > 0:
		tr.to, raw = true, args.Deposit
	case len(args.Withdraw) > 0:
		raw = args.Withdraw
	default:
		return nil, errors.New("treasury needs deposit or withdraw")
	}
	var s string
	if json.Unmarshal(raw, &s) == nil && s == "all" {
		tr.n = most
		return tr, nil
	}
	n, err := number(raw, "amount", false)
	if err != nil || n <= 0 {
		return nil, errors.New("treasury: want credits above 0 or \"all\"")
	}
	tr.n = n
	return tr, nil
}

func (tr *treasury) Start() []string {
	return []string{events.PromptPlanet, events.PromptCitadel}
}

// "You have 2,335,153 credits, and the Treasury has 0"
var transferAskRe = regexp.MustCompile(`You have ([\d,]+) credits, and the Treasury has ([\d,]+)`)

func (tr *treasury) Step(t *events.Turn, evs []events.Semantic) events.Step {
	if t == nil {
		if tr.st.prompt.Kind == events.PromptCitadel {
			tr.chose = false
			return keys("t")
		}
		tr.entered = true
		return keys("c")
	}
	for _, e := range evs {
		if x, ok := e.(*events.Treasury); ok && x.Action != "balance" {
			tr.moved = true
		}
	}
	line := strings.TrimSpace(t.Prompt.Line)
	switch t.Prompt.Kind {
	case events.PromptCitadel:
		if tr.typed {
			if !tr.moved && tr.why == "" {
				tr.why = answerLine(t.Text)
			}
			return keys("l")
		}
		return keys("t")
	case events.PromptMenu:
		if strings.HasPrefix(line, "Transfer To or From the Treasury") && !tr.chose {
			tr.chose = true
			if tr.to {
				return keys("t")
			}
			return keys("f")
		}
	case events.PromptNumber:
		if strings.HasPrefix(line, "How much to transfer?") && !tr.typed {
			tr.typed = true
			return keys(tr.count(t.Text) + "\r")
		}
	case events.PromptYesNo:
		// C on a planet with no citadel offers to build one.
		if strings.HasPrefix(line, "Do you wish to construct") {
			tr.why = "no citadel on this planet"
			return keys("n")
		}
	case events.PromptPause:
		return keys("\r")
	case events.PromptPlanet:
		switch {
		case tr.moved:
			return ok()
		case tr.why != "":
			return fail(events.ReasonRefused, tr.why)
		}
		return fail(events.ReasonRefused, said(t)) // "Be patient, ..."
	}
	return unexpected(t)
}

// answerLine is the game's first words after the amount typed: "There
// isn't that much in the Treasury."
func answerLine(text string) string {
	ls := strings.Split(text, "\n")
	for _, l := range ls[min(1, len(ls)):] {
		if l = strings.TrimSpace(l); l != "" {
			return l
		}
	}
	return ""
}

// count is the amount to type: "all" is the credits aboard for a
// deposit, the treasury's balance for a withdrawal.
func (tr *treasury) count(text string) string {
	if tr.n != most {
		return strconv.Itoa(int(tr.n))
	}
	m := transferAskRe.FindStringSubmatch(text)
	if m == nil {
		return "0"
	}
	if tr.to {
		return strings.ReplaceAll(m[1], ",", "")
	}
	return strings.ReplaceAll(m[2], ",", "")
}

// commission applies for a Federal commission at the StarDock's police
// (P, A): granted from alignment 500, it sets alignment to 1,000 and
// lets the Shipyards sell the Imperial StarShip.
type commission struct {
	st      *state
	docked  bool
	applied bool
	granted bool
	why     string
}

func (c *commission) Start() []string { return []string{events.PromptCommand, events.PromptStardock} }

func (c *commission) Step(t *events.Turn, evs []events.Semantic) events.Step {
	if t == nil {
		if c.st.prompt.Kind == events.PromptStardock {
			return c.atDock(c.st.prompt)
		}
		v := c.st.view
		if v == nil || v.Sector != c.st.sector || v.Port == nil || v.Port.Class != 9 {
			return fail(events.ReasonNoPort, "the Federal police are at the StarDock")
		}
		return keys("p")
	}
	if c.applied && !c.granted && c.why == "" {
		switch {
		case strings.Contains(t.Text, "Congratulations"), strings.Contains(t.Text, "already are commissioned"):
			c.granted = true
		case strings.Contains(t.Text, "not worthy"):
			c.why = "not worthy: alignment too low"
		}
	}
	line := strings.TrimSpace(t.Prompt.Line)
	switch t.Prompt.Kind {
	case events.PromptMenu:
		if strings.HasPrefix(line, "Enter your choice") && !c.docked {
			c.docked = true
			return keys("s")
		}
	case events.PromptStardock:
		return c.atDock(t.Prompt)
	case events.PromptPause:
		return keys("\r")
	case events.PromptCommand:
		switch {
		case c.granted:
			return ok()
		case !c.applied:
			return fail(events.ReasonUnexpected, "did not reach the police: "+said(t))
		}
		if c.why == "" {
			c.why = "not granted"
		}
		return fail(events.ReasonRefused, c.why)
	}
	return unexpected(t)
}

// atDock goes to the police, applies, then leaves them and the StarDock.
func (c *commission) atDock(p events.Prompt) events.Step {
	line := strings.TrimSpace(p.Line)
	switch {
	case strings.HasPrefix(line, "<FedPolice>") && !c.applied:
		c.applied = true
		return keys("a")
	case c.applied:
		return keys("l")
	}
	return keys("p")
}
