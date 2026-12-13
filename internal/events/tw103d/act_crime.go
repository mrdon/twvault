package tw103d

import (
	"fmt"
	"math"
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
	stock   int    // the product's on-dock stock, from the steal screen; -1 unknown
	want    int    // the holds to steal, once the swipe prompt is seen
	typed   string // a count typed without Enter, to see what the game echoes
}

func newSteal(st *state, product string, count amount) (events.Actor, error) {
	if !slices.Contains(products, product) {
		return nil, fmt.Errorf("steal needs a product: fuel_ore, organics or equipment")
	}
	if count == 0 {
		return nil, fmt.Errorf("steal needs a count above 0, or \"max\"")
	}
	return &steal{st: st, product: product, count: count, stock: -1}, nil
}

func (s *steal) Start() []string { return []string{events.PromptCommand} }

var (
	// "How many holds of Fuel Ore to swipe? [42]": the default is the
	// empty holds. What follows the bracket is the count typed so far.
	swipeRe = regexp.MustCompile(`^How many holds of .+ to swipe\? \[([\d,]+)\]\s*(\S*)`)
	// The steal screen's rows: "Equipment  Buying     837     883       0",
	// trading, on dock, on board.
	dockRe = regexp.MustCompile(`(?m)^(Fuel Ore|Organics|Equipment)\s+\S+\s+[\d,]+\s+([\d,]+)\s+[\d,]+\s*$`)
)

// swipeCap is the longest count the swipe prompt takes. 1.03d reads
// three digits; twvault's steal-holds fix once cut that to two, so the
// session learns it from the game's echo (state.swipeDigits) rather
// than trusting either.
func (st *state) swipeCap() int {
	d := st.swipeDigits
	if d == 0 {
		d = 3
	}
	return int(math.Pow10(d)) - 1
}

// learnSwipe reads the swipe prompt's input length from t, the turn
// after a swipe prompt at line, when a count was typed into an empty
// field: a shorter echo is the field's length (digits dropped unechoed:
// "100" typed showed "10" and stole 10), a whole echo of three digits
// shows the stock game's length.
func (st *state) learnSwipe(line string, t *events.Turn) {
	m := swipeRe.FindStringSubmatch(line)
	if m == nil || m[2] != "" {
		return
	}
	typed := strings.TrimRight(t.Keys, "\r\n")
	if typed == "" || strings.Trim(typed, "0123456789") != "" {
		return
	}
	echo := ""
	if e := swipeRe.FindStringSubmatch(strings.TrimSpace(t.Prompt.Line)); e != nil {
		echo = e[2] // still at the prompt: typed without Enter
	} else if ls := strings.SplitN(t.Text, "\n", 2); len(ls) > 0 {
		echo = strings.TrimSpace(ls[0])
	}
	switch {
	case echo == "" || !strings.HasPrefix(typed, echo):
	case len(echo) < len(typed):
		st.swipeDigits = len(echo)
	case len(echo) >= 3:
		st.swipeDigits = len(echo)
	}
}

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
			s.stock = onDock(t.Text, s.product)
			return keys(strconv.Itoa(slices.Index(products, s.product) + 1))
		}
	case events.PromptNumber:
		if m := swipeRe.FindStringSubmatch(line); m != nil {
			return s.swipe(m)
		}
	case events.PromptCommand:
		return crimeEnd(&s.th, t, evs, "stole")
	}
	return unexpected(t)
}

// swipe answers the swipe prompt, m its match. Enter steals the
// default, every empty hold, but only when the port has that many on
// dock: otherwise the game refuses and steals nothing, as it does for
// any count above the stock. A count longer than the game is known to
// read is typed without Enter first, to see the echo: a field shorter
// than the count drops the rest, and Enter would steal the cut number.
func (s *steal) swipe(m []string) events.Step {
	if s.typed != "" {
		echo := m[2]
		if echo == s.typed {
			return keys("\r")
		}
		s.typed = ""
		limit := s.st.swipeCap()
		if s.st.swipeDigits == 0 {
			limit = 99 // an echo that says nothing: the shorter field
		}
		return keys(strings.Repeat("\b", len(echo)) + fmt.Sprint(min(s.want, limit), "\r"))
	}
	empty, _ := strconv.Atoi(strings.ReplaceAll(m[1], ",", ""))
	s.want = empty
	if s.count != most {
		s.want = min(empty, int(s.count))
	} else if s.stock < 0 || s.stock >= empty {
		return keys("\r") // the default: every empty hold
	}
	if s.stock >= 0 {
		s.want = min(s.want, s.stock)
	}
	n := fmt.Sprint(min(s.want, s.st.swipeCap()))
	if s.st.swipeDigits == 0 && len(n) > 2 {
		s.typed = n
		return keys(n)
	}
	return keys(n + "\r")
}

// onDock is the product's on-dock stock on the steal screen in text,
// -1 if it isn't shown.
func onDock(text, product string) int {
	for _, m := range dockRe.FindAllStringSubmatch(text, -1) {
		if strings.ReplaceAll(strings.ToLower(m[1]), " ", "_") == product {
			n, _ := strconv.Atoi(strings.ReplaceAll(m[2], ",", ""))
			return n
		}
	}
	return -1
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
