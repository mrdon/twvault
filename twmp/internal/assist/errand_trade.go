package assist

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/world"
)

// Trading at the port the ship is at (F14): sell what it buys, then
// fill the holds with one product. Which product is the player's
// answer; the default is what a known pair partner buys from this
// port, so the load has somewhere to go next door, else the dearest
// product the port sells (equipment, organics, fuel ore). With then
// set it is a one-shot trip over a pair: trade here, sail next door,
// trade there.
type tradeHere struct {
	running
	buy     string // the product to fill the holds with here; "" sells only
	then    int    // the pair partner to sail to and trade at; 0: none
	haggle  string // the trade action's haggle mode
	docks   int    // trades done
	plotted bool
	low     string // why the trip bought no load: a port drained (stock.go)
	noBuy   bool   // too few turns above the reserve to carry a load over
	done    []dockTrades
}

// dockTrades is what one dock traded, for the note.
type dockTrades struct {
	sector int
	trades []events.TradeResult
}

const nothing = "Nothing"

func (e *tradeHere) label() string {
	if e.then != 0 {
		return fmt.Sprintf("Trading → %d", e.then)
	}
	return "Trading"
}

func (e *tradeHere) progress() string { return "" }

func (e *tradeHere) next(h *helper, d *events.Done) (step, end) {
	w := h.w
	if d != nil {
		if !d.OK {
			return step{}, fail(failed(d) + e.summary())
		}
		switch d.Action {
		case "plot":
			d = nil
		case "trade":
			e.docks++
			if len(d.Trades) > 0 {
				e.done = append(e.done, dockTrades{w.Here, d.Trades})
			}
		}
	}
	if e.stopped {
		return step{}, stopped("Stopped." + e.summary())
	}
	switch {
	case e.docks == 0:
		buy := e.buy
		if e.then != 0 && h.short(2*h.cost(step{action: "trade"})+h.cost(step{"move", map[string]any{"sector": e.then}})) {
			// No turns to sell a load next door: sell here and stop.
			buy, e.noBuy = "", true
		}
		if e.then != 0 && buy != "" {
			// A load only while both ports have it to trade (F17).
			if e.low = cmp.Or(h.low(w.Here, buy, h.nb.stopAt()), h.low(e.then, buy, h.nb.stopAt())); e.low != "" {
				buy, e.noBuy = "", true
			}
		}
		if s, ok := h.dock(buy, e.haggle); ok {
			return s, end{}
		}
		return step{}, fail(fmt.Sprintf("Nothing to trade: %s.", cmp.Or(h.planTrade(w.Here).why, "nothing to do")))
	case e.noBuy && e.low != "":
		return step{}, done(strings.TrimSpace(e.summary()))
	case e.noBuy:
		return step{}, h.keeping()
	case e.then != 0 && e.docks == 1 && w.Here != e.then:
		return h.towards(e.then, &e.plotted)
	case e.then != 0 && e.docks == 1:
		if s, ok := h.dock(h.haul(w.Here), e.haggle); ok {
			return s, end{}
		}
	}
	if len(e.done) == 0 {
		return step{}, fail(fmt.Sprintf("%d traded nothing.", w.Here))
	}
	return step{}, done(strings.TrimSpace(e.summary()))
}

// summary is what the docks traded, in the player's words: "Sold 30
// Equipment for 1,234; bought 30 Fuel Ore for 456."
func (e *tradeHere) summary() string {
	var docks []string
	for _, d := range e.done {
		var parts []string
		for _, t := range d.trades {
			verb := "bought"
			if t.Side == "sell" {
				verb = "sold"
			}
			parts = append(parts, fmt.Sprintf("%s %s %s for %s", verb, num(t.Quantity), product(t.Product), num(int(t.Price))))
		}
		s := strings.Join(parts, "; ")
		if e.then != 0 {
			s = fmt.Sprintf("at %d: %s", d.sector, s)
		}
		docks = append(docks, strings.ToUpper(s[:1])+s[1:])
	}
	why := ""
	if e.low != "" {
		why = " Bought no load: " + e.low + "."
	}
	if len(docks) == 0 {
		return why
	}
	s := " " + strings.Join(docks, ". ")
	if e.exp > 0 {
		s += ", +" + num(e.exp) + " exp"
	}
	return s + "." + why
}

// dock is the trade at the port here: sell all it buys of the cargo
// aboard (all it buys, while the cargo is unknown), and fill the holds
// with buy. ok is false when there is nothing to do.
func (h *helper) dock(buy, haggle string) (step, bool) {
	sell, room := h.sellable(h.w.Here)
	args := map[string]any{}
	if len(sell) > 0 {
		m := map[string]any{}
		for _, p := range sell {
			m[p] = "all"
		}
		args["sell"] = m
	}
	if buy != "" && h.w.Sells(h.w.Here, buy) && room != 0 && h.affordable(h.w.Here, buy) {
		args["buy"] = map[string]any{buy: "max"}
	}
	if len(args) == 0 {
		return step{}, false
	}
	args["haggle"] = haggle
	return step{"trade", args}, true
}

// sellable is the products aboard the port at s buys, and the holds
// free once they're sold (-1 when unknown).
func (h *helper) sellable(s int) ([]string, int) {
	room := emptyHolds(h.self)
	known := h.self.Status.Cargo != nil
	var sell []string
	for _, p := range world.Products {
		if h.w.Buys(s, p) && (!known || h.self.Cargo(p) > 0) {
			sell = append(sell, p)
			if room >= 0 {
				room += h.self.Cargo(p)
			}
		}
	}
	return sell, room
}

// haul is the product to fill the holds with at the port at s: what
// the nearest known pair partner buys from it, else the dearest it
// sells. "" when it sells nothing.
func (h *helper) haul(s int) string {
	for _, p := range h.pairsAt(s) {
		if c := carryFrom(p, s); c != "" {
			return c
		}
	}
	for _, p := range slices.Backward(world.Products) {
		if h.w.Sells(s, p) {
			return p
		}
	}
	return ""
}

// carryFrom is what a pair carries away from its port at s.
func carryFrom(p world.Pair, s int) string {
	if s == p.Buy {
		return p.Product
	}
	return p.Back
}

// pairsAt is the known pairs the port at s is in, with no hazard at
// either end, by the hops from s to the other end, then its sector.
func (h *helper) pairsAt(s int) []world.Pair {
	hops := h.hopsFrom(s)
	var out []world.Pair
	for _, p := range h.knownPairs(hops) {
		if (p.Buy == s || p.Sell == s) && !h.hazard(p.Buy) && !h.hazard(p.Sell) {
			out = append(out, p)
		}
	}
	other := func(p world.Pair) int { return p.Buy + p.Sell - s }
	slices.SortStableFunc(out, func(a, b world.Pair) int {
		return cmp.Or(cmp.Compare(hopsTo(hops, other(a)), hopsTo(hops, other(b))), cmp.Compare(other(a), other(b)))
	})
	return out
}

// tradeItems are the "here" items for the port the ship is at: trade
// here, always at a trading port (classes 1-8), saying why when it can
// do nothing; and the one-shot trip over the nearest pair it is in.
func (h *helper) tradeItems() []Item {
	w := h.w
	s := w.Here
	pi := w.Ports[s]
	if s == 0 || pi == nil || len(pi.Trade) != 3 || h.wrecked {
		return nil
	}
	if h.hazard(s) {
		return []Item{{ID: "trade", Label: "Trade here", Detail: "hazard",
			More: "The helper keeps out of this sector: " + h.keepOut(s)}}
	}
	pl := h.planTrade(s)
	if pl.why != "" {
		items := []Item{{ID: "trade", Label: "Trade here", Detail: pl.why,
			More: pl.more + " Running it says so and sends nothing."}}
		if it, ok := h.tradeToItem(s, pl); ok {
			items = append(items, it)
		}
		return items
	}
	choices := []string{}
	for _, p := range pl.buys {
		choices = append(choices, product(p))
	}
	choices = append(choices, nothing)
	def := nothing
	if pl.load != "" {
		def = product(pl.load)
	}
	var did, more []string
	if len(pl.sell) > 0 {
		did = append(did, "sell "+names(pl.sell))
		more = append(more, "sell all the "+names(pl.sell)+" aboard")
	}
	if pl.load != "" {
		did = append(did, "buy "+product(pl.load))
		why := "the dearest it sells"
		if len(h.pairsAt(s)) > 0 {
			why = "what the pair next door buys"
		}
		more = append(more, "fill the holds with "+product(pl.load)+" ("+why+")")
	}
	detail := strings.Join(did, ", ")
	m := strings.Join(more, ", then ") + "."
	m = strings.ToUpper(m[:1]) + m[1:]
	if pl.where != "" {
		detail += " · " + pl.where
		m += " Other cargo: " + pl.whereMore
	}
	asks := []Ask{{Prompt: "Buy", Default: def, Choices: choices}, h.keepAsk()}
	if len(pl.buys) == 0 {
		asks = asks[1:] // Nothing is the only answer: not asked (QA)
	}
	items := []Item{{ID: "trade", Label: "Trade here", Detail: detail, More: m, Asks: asks}}
	if it, ok := h.tradeToItem(s, pl); ok {
		items = append(items, it)
	}
	return items
}

// tradeToItem is the one-shot trip over the nearest pair the port at s
// is in (the rest are a pair trade away), when the pair carries
// something from here: bought here, or already aboard (QA: holds full
// of it is just when sailing on to sell is wanted).
func (h *helper) tradeToItem(s int, pl tradePlan) (Item, bool) {
	for _, p := range h.pairsAt(s) {
		c := carryFrom(p, s)
		if c == "" {
			continue
		}
		to := p.Buy + p.Sell - s
		more := fmt.Sprintf("Trade here (buying %s), sail to %d, sell it and trade there. Once.", product(c), to)
		switch {
		case slices.Contains(pl.buys, c):
		case h.sailFirst(s, c):
			more = fmt.Sprintf("Sail to %d with the %s aboard, sell it and trade there. Once.", to, product(c))
		default:
			return Item{}, false
		}
		return Item{ID: fmt.Sprintf("tradeto:%d", to), Label: fmt.Sprintf("Trade → %d", to),
			Detail: product(c) + fmt.Sprintf(" → %d", to) + h.lowTag(p), More: more,
			Asks: []Ask{h.keepAsk()}}, true
	}
	return Item{}, false
}

// sailFirst says whether a trip from s carrying c skips the dock here:
// c is aboard and the port here has nothing to do (no room to buy more,
// nothing it buys aboard).
func (h *helper) sailFirst(s int, c string) bool {
	sell, room := h.sellable(s)
	return h.self.Cargo(c) > 0 && len(sell) == 0 && room == 0
}

// tradeErrand reads a trade item's answers: "trade" (Buy, Keep turns)
// or "tradeto:<sector>" (Keep turns).
func (h *helper) tradeErrand(kind, rest string, answers []string) (*tradeHere, string, error) {
	w := h.w
	if pi := w.Ports[w.Here]; pi == nil || len(pi.Trade) != 3 {
		return nil, "", errors.New("No port here.")
	}
	if h.hazard(w.Here) {
		return nil, "", errors.New(h.keepOut(w.Here))
	}
	pl := h.planTrade(w.Here)
	if pl.why != "" && kind != "tradeto" {
		// Said, not docked: a dock that trades nothing costs a turn.
		return nil, "", fmt.Errorf("Nothing to trade: %s.", pl.why)
	}
	mode := h.nb.haggleMode()
	if mode == "best" && h.bestRefused {
		mode = "auto"
	}
	e := &tradeHere{haggle: mode}
	if kind == "tradeto" {
		var to int
		if _, err := fmt.Sscanf(rest, "%d", &to); err != nil {
			return nil, "", errors.New("Trade where?")
		}
		i := slices.IndexFunc(h.pairsAt(w.Here), func(p world.Pair) bool { return p.Buy+p.Sell-w.Here == to })
		if i < 0 {
			return nil, "", fmt.Errorf("%d and %d are no longer a pair you know.", w.Here, to)
		}
		e.then, e.buy = to, carryFrom(h.pairsAt(w.Here)[i], w.Here)
		ports := []int{w.Here, to}
		switch {
		case h.sailFirst(w.Here, e.buy):
			// Nothing to do here: sail, sell there, trade there.
			e.docks, ports = 1, ports[1:]
		case pl.why != "":
			return nil, "", fmt.Errorf("Nothing to trade: %s.", pl.why)
		}
		for _, s := range ports {
			if why := h.low(s, e.buy, h.nb.stopAt()); why != "" {
				return nil, "", fmt.Errorf("Not started: %s; %s.", why, h.regrows(s, e.buy, h.nb.stopAt()))
			}
		}
		return e, fmt.Sprintf("Trade → %d", to), nil
	}
	buyAnswer := answer(answers, 0)
	if len(pl.buys) == 0 {
		buyAnswer = nothing // not asked: Keep turns came first
	}
	switch a := buyAnswer; {
	case a == "":
		e.buy = pl.load
	case strings.EqualFold(a, nothing) || strings.EqualFold(a, "none"):
	default:
		p, ok := groupOf(a)
		if !ok || !w.Sells(w.Here, p) {
			return nil, "", errors.New("Buy what? A product sold here, or Nothing.")
		}
		if !h.affordable(w.Here, p) {
			return nil, "", fmt.Errorf("%s credits won't buy any %s here.", num(int(w.Credits())), product(p))
		}
		e.buy = p
	}
	redo := "Trade here"
	if e.buy == "" {
		redo += ", buy nothing"
	} else if buyAnswer != "" {
		redo += ", buy " + product(e.buy)
	}
	return e, redo, nil
}
