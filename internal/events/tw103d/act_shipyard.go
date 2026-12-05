package tw103d

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/mrdon/twvault/internal/events"
)

// The StarDock's Federation Shipyards (1.03d registered; closed in the
// unregistered game): ship_specs reads the catalogue, buy_ship trades
// the ship in for a new one. Both dock at the StarDock (P, S), go to the
// Shipyards (S), and leave the Shipyards and the StarDock (L, L).

var (
	shipListRe    = regexp.MustCompile(`^<(\d+)> (.+?)(?:\s{2,}([\d,]+))?$`)
	tradeInRe     = regexp.MustCompile(`^Trade-in\s+Value\s*:\s*([\d,]+)`)
	shipCostRe    = regexp.MustCompile(`^The cost for one of those is ([\d,]+)`)
	shipClassRe   = regexp.MustCompile(`Ship Class : (.+)$`)
	shipAskPrefix = "Which ship are you interested in"
)

// shipyard is the docking and leaving both actions share; task works
// the Shipyards' own prompts and says when it is done.
type shipyard struct {
	st      *state
	docked  bool
	inYards bool // reached the Shipyards
	key     string
	task    func(t *events.Turn) (events.Step, bool)
	done    bool // the task is over: leave
	tried   bool // S typed at the StarDock
	closed  string
	failed  *events.Step
	finish  func() events.Step
}

func (y *shipyard) Start() []string { return []string{events.PromptCommand, events.PromptStardock} }

func (y *shipyard) Step(t *events.Turn, evs []events.Semantic) events.Step {
	if t == nil {
		if y.st.prompt.Kind == events.PromptStardock {
			return y.atDock(y.st.prompt)
		}
		v := y.st.view
		if v == nil || v.Sector != y.st.sector || v.Port == nil || v.Port.Class != 9 {
			return fail(events.ReasonNoPort, "the Shipyards are at the StarDock")
		}
		return keys("p")
	}
	line := strings.TrimSpace(t.Prompt.Line)
	if y.inYards && !y.done && !strings.HasPrefix(line, "<Shipyards>") || strings.HasPrefix(line, shipAskPrefix) {
		if s, over := y.task(t); !over {
			return s
		}
		y.done = true
		if strings.HasPrefix(line, shipAskPrefix) {
			return keys("l")
		}
	}
	switch t.Prompt.Kind {
	case events.PromptMenu:
		if strings.HasPrefix(line, "Enter your choice") && !y.docked {
			y.docked = true
			return keys("s")
		}
	case events.PromptStardock:
		return y.atDock(t.Prompt)
	case events.PromptPause:
		return keys("\r")
	case events.PromptCommand:
		if y.closed != "" {
			return fail(events.ReasonRefused, y.closed)
		}
		if !y.inYards {
			return fail(events.ReasonUnexpected, "did not reach the Shipyards: "+said(t))
		}
		if y.failed != nil {
			return *y.failed
		}
		return y.finish()
	}
	return unexpected(t)
}

// atDock goes into the Shipyards and starts the task, then leaves.
func (y *shipyard) atDock(p events.Prompt) events.Step {
	line := strings.TrimSpace(p.Line)
	switch {
	case strings.HasPrefix(line, "<Shipyards>"):
		if !y.inYards {
			y.inYards = true
			return keys(y.key)
		}
		y.done = true
		return keys("l")
	case y.inYards || y.closed != "":
		return keys("l") // out of the StarDock
	case strings.HasPrefix(line, "<"):
		if !strings.HasPrefix(line, "<StarDock>") {
			return keys("l") // another shop
		}
	}
	if y.tried {
		// S again at the StarDock: the Shipyards didn't open (the
		// unregistered game keeps them closed).
		y.closed = "the Shipyards are closed"
		return keys("l")
	}
	y.tried = true
	return keys("s")
}

// shipList reads a Shipyards list's lines: number to class, and cost
// when the list shows it.
func shipList(text string) (map[int]string, map[int]int) {
	names, costs := map[int]string{}, map[int]int{}
	for _, l := range strings.Split(text, "\n") {
		if m := shipListRe.FindStringSubmatch(strings.TrimSpace(l)); m != nil {
			n, _ := strconv.Atoi(m[1])
			names[n] = m[2]
			if m[3] != "" {
				costs[n], _ = strconv.Atoi(strings.ReplaceAll(m[3], ",", ""))
			}
		}
	}
	return names, costs
}

// newShipSpecs examines every ship in the catalogue: ship_spec events
// carry them.
func newShipSpecs(st *state) events.Actor {
	y := &shipyard{st: st, key: "e"}
	listed, next, last, seen := false, 0, 0, 0
	y.task = func(t *events.Turn) (events.Step, bool) {
		if !strings.HasPrefix(strings.TrimSpace(t.Prompt.Line), shipAskPrefix) {
			return unexpected(t), false
		}
		if names, _ := shipList(t.Text); len(names) > 0 && !listed {
			listed = true
			for n := range names {
				last = max(last, n)
			}
		}
		if !listed {
			return keys("?"), false
		}
		if strings.Contains(t.Text, "Ship Base Cost") {
			seen++
		}
		if next >= last {
			return events.Step{}, true
		}
		next++
		return keys(fmt.Sprint(next, "\r")), false
	}
	y.finish = func() events.Step {
		if seen == 0 {
			return fail(events.ReasonRefused, "no ship's specs were shown")
		}
		return ok()
	}
	return y
}

// newBuyShip trades the ship in for a new one of class ship (its number
// or its name) named name.
func newBuyShip(st *state, ship, name string) (events.Actor, error) {
	ship = strings.TrimSpace(ship)
	if ship == "" {
		return nil, fmt.Errorf("buy_ship needs ship: a class number or name")
	}
	nm, err := mailLine(name)
	switch {
	case err != nil:
		return nil, fmt.Errorf("name: %v", err)
	case strings.TrimSpace(nm) == "":
		return nil, fmt.Errorf("buy_ship needs name")
	case len(nm) > shipNameMax:
		return nil, fmt.Errorf("name is %d characters; the game takes %d", len(nm), shipNameMax)
	}
	num, _ := strconv.Atoi(ship)
	y := &shipyard{st: st, key: "b"}
	bought := &events.ShipBought{Name: nm}
	asked, agreed, named, listed := false, false, false, false
	why := ""
	y.task = func(t *events.Turn) (events.Step, bool) {
		line := strings.TrimSpace(t.Prompt.Line)
		for _, l := range strings.Split(t.Text, "\n") {
			l = strings.TrimSpace(l)
			if m := tradeInRe.FindStringSubmatch(l); m != nil {
				bought.TradeIn, _ = strconv.Atoi(strings.ReplaceAll(m[1], ",", ""))
			}
			if m := shipCostRe.FindStringSubmatch(l); m != nil {
				bought.Cost, _ = strconv.Atoi(strings.ReplaceAll(m[1], ",", ""))
			}
			if m := shipClassRe.FindStringSubmatch(l); m != nil {
				bought.Class = strings.TrimSpace(m[1])
			}
		}
		switch {
		case strings.HasPrefix(line, "Still interested"):
			return keys("y"), false
		case strings.HasPrefix(line, shipAskPrefix):
			if asked {
				why = said(t)
				return events.Step{}, true // refused: back at the question
			}
			if num == 0 {
				names, _ := shipList(t.Text)
				for n, c := range names {
					if strings.EqualFold(c, ship) {
						num = n
					}
				}
				if num == 0 {
					if listed {
						why = "no ship class " + ship
						return events.Step{}, true
					}
					listed = true
					return keys("?"), false
				}
			}
			asked = true
			return keys(fmt.Sprint(num, "\r")), false
		case strings.HasPrefix(line, "Want to buy it?"):
			agreed = true
			return keys("y"), false
		case strings.HasPrefix(line, "What do you want to name this ship"):
			named = true
			return keys(nm + "\r"), false
		case t.Prompt.Kind == events.PromptYesNo:
			why = said(t)
			return keys("n"), false
		}
		if !named {
			why = said(t)
		}
		return events.Step{}, true
	}
	y.finish = func() events.Step {
		if !agreed || !named {
			if strings.Contains(strings.ToLower(why), "afford") || strings.Contains(strings.ToLower(why), "credits") {
				return fail(events.ReasonCredits, why)
			}
			return fail(events.ReasonRefused, why)
		}
		s := ok()
		s.Done.Ship = bought
		return s
	}
	return y, nil
}
