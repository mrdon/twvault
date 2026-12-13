package tw103d

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/mrdon/twvault/internal/events"
)

// Stealing and robbing both go through the port's thievery menu: P,
// R, a pause, then "(R)ob this port, (S)teal product or (Q)uit".

// thievery answers the prompts on the way to the thievery menu. It
// returns the step to take and true, or false at the menu itself and
// at prompts it does not know.
type thievery struct {
	docked bool
	noRob  bool // the port's menu had no Rob: a new trader's does not
}

func (th *thievery) step(t *events.Turn) (events.Step, bool) {
	line := strings.TrimSpace(t.Prompt.Line)
	switch {
	case t.Prompt.Kind == events.PromptMenu && strings.HasPrefix(line, "Enter your choice") && !th.docked:
		th.docked = true
		// Without "<R> Rob this Port", R would take the menu's default:
		// trading.
		if !strings.Contains(t.Text, "<R> Rob this Port") {
			th.noRob = true
			return keys("q"), true
		}
		return keys("r"), true
	case t.Prompt.Kind == events.PromptPause:
		return keys("\r"), true
	}
	return events.Step{}, false
}

// atTradingPort fails unless the sector shown is the ship's and has a
// port that trades.
func atTradingPort(st *state) *events.Step {
	v := st.view
	if v == nil || v.Sector != st.sector || v.Port == nil || v.Port.Class < 1 || v.Port.Class > 8 {
		s := fail(events.ReasonNoPort, "no trading port in this sector")
		return &s
	}
	return nil
}

// crimeEnd reports a steal or a robbery, back at the command prompt:
// the notice that says it worked, or why not.
func crimeEnd(th *thievery, t *events.Turn, evs []events.Semantic, worked string) events.Step {
	switch {
	case th.noRob:
		return fail(events.ReasonRefused, "the port's menu offers no Rob")
	case noticeOf(evs, worked) != nil:
		return ok()
	case noticeOf(evs, "busted") != nil:
		return fail(events.ReasonBusted, "busted: the port took holds and cargo")
	case noticeOf(evs, "no_turns") != nil:
		return fail(events.ReasonNoTurns, "no turns left")
	}
	return fail(events.ReasonRefused, said(t))
}

// steal takes product from the port's stock: S at the thievery menu.
type steal struct {
	st      *state
	product string
	count   amount
	th      thievery
	asked   bool
}

func newSteal(st *state, product string, count amount) (events.Actor, error) {
	if !slices.Contains(products, product) {
		return nil, fmt.Errorf("steal needs a product: fuel_ore, organics or equipment")
	}
	if count == 0 {
		return nil, fmt.Errorf("steal needs a count above 0, or \"max\"")
	}
	return &steal{st: st, product: product, count: count}, nil
}

func (s *steal) Start() []string { return []string{events.PromptCommand} }

// "How many holds of Fuel Ore to swipe? [42]": the default is the
// empty holds.
var swipeRe = regexp.MustCompile(`^How many holds of .+ to swipe\? \[([\d,]+)\]`)

// maxSwipe is the most a typed count can steal: the swipe prompt reads
// two digits and drops the rest, so "100" stole 10 (measured December
// 2026: SSM's steals of 100 and more took 10 holds each). "max" takes
// the default with Enter, typing no digits; whether the game then
// steals more than 99 is not measured.
const maxSwipe = 99

func (s *steal) Step(t *events.Turn, evs []events.Semantic) events.Step {
	if t == nil {
		if f := atTradingPort(s.st); f != nil {
			return *f
		}
		return keys("p")
	}
	if st, ok := s.th.step(t); ok {
		return st
	}
	line := strings.TrimSpace(t.Prompt.Line)
	switch t.Prompt.Kind {
	case events.PromptMenu:
		if strings.HasPrefix(line, "(R)ob this port, (S)teal product") && !s.asked {
			return keys("s")
		}
		if strings.HasPrefix(line, "Which product?") && !s.asked {
			s.asked = true
			return keys(strconv.Itoa(slices.Index(products, s.product) + 1))
		}
	case events.PromptNumber:
		if m := swipeRe.FindStringSubmatch(line); m != nil {
			if s.count == most {
				return keys("\r") // the default: every empty hold
			}
			n, _ := strconv.Atoi(strings.ReplaceAll(m[1], ",", ""))
			return keys(fmt.Sprint(min(n, int(s.count), maxSwipe), "\r"))
		}
	case events.PromptCommand:
		return crimeEnd(&s.th, t, evs, "stole")
	}
	return unexpected(t)
}

// rob embezzles the port's credits: R at the thievery menu.
type rob struct {
	st      *state
	credits amount
	th      thievery
	asked   bool
}

func (r *rob) Start() []string { return []string{events.PromptCommand} }

// "The Trade Journals estimate this port has in excess of 261 creds
// onhand"
var robEstimateRe = regexp.MustCompile(`estimate this port has in excess of ([\d,]+) creds`)

func (r *rob) Step(t *events.Turn, evs []events.Semantic) events.Step {
	if t == nil {
		if f := atTradingPort(r.st); f != nil {
			return *f
		}
		return keys("p")
	}
	if st, ok := r.th.step(t); ok {
		return st
	}
	line := strings.TrimSpace(t.Prompt.Line)
	switch t.Prompt.Kind {
	case events.PromptMenu:
		if strings.HasPrefix(line, "(R)ob this port, (S)teal product") && !r.asked {
			r.asked = true
			return keys("r")
		}
	case events.PromptNumber:
		if strings.HasPrefix(line, "How many credits do you want to try to embezzle") {
			n := int(r.credits)
			if m := robEstimateRe.FindStringSubmatch(t.Text); m != nil && r.credits == most {
				n, _ = strconv.Atoi(strings.ReplaceAll(m[1], ",", ""))
			}
			if n < 0 {
				n = 0 // no estimate: give up
			}
			return keys(fmt.Sprint(n, "\r"))
		}
	case events.PromptCommand:
		return crimeEnd(&r.th, t, evs, "robbed")
	}
	return unexpected(t)
}
