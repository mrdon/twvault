package tw103d

import (
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/mrdon/twvault/internal/events"
)

// The keys that choose each item: at a class 0 port's "Which item do
// you wish to buy? (A,B,C,Q,?)", and at the Hardware Emporium's "So
// what are you looking for (?)". Item names are the buy event's.
var (
	solItems = map[string]string{"holds": "a", "fighters": "b", "shields": "c"}
	empItems = map[string]string{
		"atomic_detonators": "a", "beacons": "b", "corbomite": "c", "cloaks": "d",
		"ether_probes": "e", "planet_scanner": "f", "mines": "m", "mine_disruptors": "s",
		"genesis_torpedoes": "t", "density_scanner": "r", "holo_scanner": "r",
		"psychic_probe": "y", "photon_missiles": "p", "transwarp": "w",
	}
	// One of each at most: the Emporium installs them.
	oneOff = map[string]bool{"planet_scanner": true, "psychic_probe": true,
		"density_scanner": true, "holo_scanner": true, "transwarp": true}
)

// buy buys ship equipment at the sector's class 0 port (T) or at the
// StarDock: holds, fighters and shields in its Shipyards ("Buy Class 0
// Items", the class 0 port's menu), the rest at its Hardware Emporium.
// Then it goes back to the command prompt.
type buy struct {
	st                      *state
	items                   map[string]amount
	order                   []string // items still to buy, in order
	cur                     string   // the item being bought
	place                   string   // "sol", "yards" or "emporium"
	docked, inShop, leaving bool

	bought []events.BuyResult
	poor   bool // the game said the credits would not cover one
	holds  int  // the holds a class 0 port's table said can be bought, -1 before
}

func newBuy(st *state, raw json.RawMessage) (events.Actor, error) {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil || len(m) == 0 {
		return nil, fmt.Errorf("buy needs items: {item: count}")
	}
	b := &buy{st: st, items: map[string]amount{}, holds: -1}
	for item, v := range m {
		if solItems[item] == "" && empItems[item] == "" {
			return nil, fmt.Errorf("unknown item %q", item)
		}
		var n int
		var s string
		switch {
		case json.Unmarshal(v, &n) == nil && n > 0:
			b.items[item] = amount(n)
		case json.Unmarshal(v, &s) == nil && s == "max":
			b.items[item] = most
		default:
			return nil, fmt.Errorf("%s: want a number above 0 or \"max\"", item)
		}
		if oneOff[item] && b.items[item] > 1 {
			return nil, fmt.Errorf("%s: the ship takes only one", item)
		}
	}
	if b.items["density_scanner"] != 0 && b.items["holo_scanner"] != 0 {
		return nil, fmt.Errorf("the ship takes one long range scanner: density_scanner or holo_scanner")
	}
	// In the shop menu's order.
	b.order = slices.SortedFunc(maps.Keys(b.items), func(x, y string) int {
		return strings.Compare(solItems[x]+empItems[x]+x, solItems[y]+empItems[y]+y)
	})
	return b, nil
}

func (b *buy) Start() []string { return []string{events.PromptCommand} }

var (
	// "How many Beacons do you want (Max 50) [0] ?", "How many K-3A
	// fighters do you want to buy (Max 2,470) [0] ?"
	buyMaxRe = regexp.MustCompile(`\(Max ([\d,]+)\)`)
	// A class 0 port's table: "A  Cargo holds     :  646 credits / next
	// hold         55", the last number being how many the player can
	// buy (holds have no Max in their prompt).
	solTableRe = regexp.MustCompile(`^A  Cargo holds .* ([\d,]+)$`)
	noMoneyRe  = regexp.MustCompile(`You (don't have enough money|can not afford it)`)
)

func (b *buy) Step(t *events.Turn, evs []events.Semantic) events.Step {
	if t == nil {
		return b.begin()
	}
	if noticeOf(evs, "no_turns") != nil {
		return fail(events.ReasonNoTurns, "no turns left")
	}
	for _, e := range evs {
		if e, ok := e.(*events.Buy); ok && e.Item == b.cur {
			b.bought = append(b.bought, events.BuyResult{Item: e.Item, Count: e.Count, Price: e.Price})
		}
	}
	if noMoneyRe.MatchString(t.Text) {
		b.poor = true
	}
	// The table comes with the shop's menu, before holds are asked.
	for _, l := range strings.Split(t.Text, "\n") {
		if m := solTableRe.FindStringSubmatch(strings.TrimSpace(l)); m != nil {
			b.holds, _ = strconv.Atoi(strings.ReplaceAll(m[1], ",", ""))
		}
	}
	line := strings.TrimSpace(t.Prompt.Line)
	switch t.Prompt.Kind {
	case events.PromptMenu:
		switch {
		case strings.HasPrefix(line, "Enter your choice") && !b.docked:
			b.docked = true
			if b.place == "sol" {
				return keys("t")
			}
			return keys("s") // land on the StarDock
		case strings.HasPrefix(line, "Which item do you wish to buy?"):
			if b.place == "yards" {
				return b.next(solItems, "l") // "(A,B,C,L,?)"
			}
			return b.next(solItems, "q")
		case strings.HasPrefix(line, "Which would you like? (H/D/Quit)"):
			if b.cur == "holo_scanner" {
				return keys("h\r")
			}
			return keys("d\r")
		}
	case events.PromptStardock:
		switch {
		case strings.HasPrefix(line, "<StarDock>"):
			if b.inShop || b.leaving {
				return keys("l") // back to the ship
			}
			b.inShop = true
			if b.place == "yards" {
				return keys("s")
			}
			return keys("h")
		case strings.HasPrefix(line, "<Shipyards>"):
			if b.leaving {
				return keys("l")
			}
			return keys("p") // Buy Class 0 Items
		case strings.HasPrefix(line, "<Hardware Emporium>"):
			return b.next(empItems, "l")
		}
	case events.PromptNumber:
		if strings.HasPrefix(line, "How many") {
			return keys(fmt.Sprint(b.count(line), "\r"))
		}
	case events.PromptYesNo:
		// Holds at a class 0 port: "Are you still interested in buying
		// them?"; the Emporium's gadgets: "... interested?".
		if strings.HasPrefix(line, "Are you still interested") || strings.HasSuffix(line, "interested?") {
			return keys("y")
		}
	case events.PromptPause:
		return keys("\r")
	case events.PromptCommand:
		if b.docked {
			return b.end()
		}
	}
	return unexpected(t)
}

// begin checks the sector's port sells what was asked for.
func (b *buy) begin() events.Step {
	v := b.st.view
	if v == nil || v.Sector != b.st.sector || v.Port == nil {
		return fail(events.ReasonNoPort, "no port in this sector")
	}
	shop := map[int]string{0: "sol", 9: "emporium"}[v.Port.Class]
	if shop == "" {
		return fail(events.ReasonNoPort, "equipment is sold at class 0 ports and the StarDock")
	}
	// At the StarDock holds, fighters and shields are the Shipyards'
	// (1.03d's MENUFILE.TXT: "<P> Buy Class 0 Items"); the rest is the
	// Hardware Emporium's.
	if shop == "emporium" && slices.ContainsFunc(b.order, func(it string) bool { return solItems[it] != "" }) {
		if slices.ContainsFunc(b.order, func(it string) bool { return solItems[it] == "" }) {
			return fail(events.ReasonRefused, "at the StarDock, buy holds, fighters and shields (Shipyards) apart from Emporium gear")
		}
		shop = "yards"
	}
	b.place = shop
	sold := solItems
	if shop == "emporium" {
		sold = empItems
	}
	var not []string
	for _, item := range b.order {
		if sold[item] == "" {
			not = append(not, item)
		}
	}
	if len(not) > 0 {
		return fail(events.ReasonRefused, "not sold here: "+strings.Join(not, ", "))
	}
	return keys("p")
}

// next chooses the next item to buy, or leaves the shop.
func (b *buy) next(sold map[string]string, leave string) events.Step {
	if len(b.order) == 0 {
		b.cur, b.leaving = "", true
		return keys(leave)
	}
	b.cur, b.order = b.order[0], b.order[1:]
	return keys(sold[b.cur])
}

// count answers a "How many" prompt for the current item.
func (b *buy) count(line string) int {
	limit := -1 // unknown
	if m := buyMaxRe.FindStringSubmatch(line); m != nil {
		limit, _ = strconv.Atoi(strings.ReplaceAll(m[1], ",", ""))
	} else if b.cur == "holds" {
		limit = b.holds
	}
	n := b.items[b.cur]
	switch {
	case n == most && limit >= 0:
		return limit
	case n == most:
		return 0 // "max" with no limit shown: buy none rather than guess
	case limit >= 0:
		return min(int(n), limit)
	}
	return int(n)
}

// end reports what was bought, back at the command prompt.
func (b *buy) end() events.Step {
	var missed []string
	for item := range b.items {
		if !slices.ContainsFunc(b.bought, func(r events.BuyResult) bool { return r.Item == item }) {
			missed = append(missed, item)
		}
	}
	s := ok()
	if len(missed) > 0 {
		slices.Sort(missed)
		reason := events.ReasonRefused
		if b.poor {
			reason = events.ReasonCredits
		}
		s = fail(reason, "not bought: "+strings.Join(missed, ", "))
	}
	s.Done.Bought = b.bought
	return s
}
