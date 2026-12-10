package assist

import (
	"fmt"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/world"
)

// pairTrade buys at one port of a pair and sells next door, back and
// forth: a round is a sale at the far port, the one it didn't start
// trading at.
type pairTrade struct {
	running
	p       world.Pair
	rounds  int
	round   int
	haggle  string // the trade action's haggle mode
	home    int    // the port it first traded at; 0 before
	credits int64  // aboard at the start, for the profit so far
	profit  int64
	traded  bool // the last action was a trade here
	plotted bool // a course was plotted to find a route (towards)
	// noBuy: too few turns above the reserve to sail a load over and
	// sell it, so this dock sells only and the errand ends after.
	noBuy bool
	// stopAt is the port percent to stop at; low, once set, why a port
	// can't make another round: this dock sells only, then it stops
	// (stock.go).
	stopAt   int
	low      string
	awaySold bool // the last dock away from home sold something
}

func (e *pairTrade) label() string { return fmt.Sprintf("Pair %d ⇄ %d", e.p.Buy, e.p.Sell) }

func (e *pairTrade) progress() string {
	return fmt.Sprintf("round %d of %d, %s cr", min(e.round+1, e.rounds), e.rounds, signed(e.profit))
}

func (e *pairTrade) next(h *helper, d *events.Done) (step, end) {
	w := h.w
	if d != nil {
		e.profit = w.Credits() - e.credits
		if !d.OK {
			return step{}, fail(failed(d) + e.summary())
		}
		if d.Action == "plot" { // a course found, not a step taken
			d = nil
		}
		if e.p.Unsure {
			// Seen by holo scan: the far port, once shown, may have no
			// warp back, and every round would go the long way.
			p, ok := h.pairOf(e.p.Buy, e.p.Sell)
			if !ok {
				return step{}, fail(fmt.Sprintf("Stopped: %d ⇄ %d has no warp back.%s", e.p.Buy, e.p.Sell, e.summary()))
			}
			e.p.Unsure = p.Unsure
		}
	}
	if d != nil {
		e.traded = d.Action == "trade"
		if e.traded && len(d.Trades) == 0 {
			return step{}, fail(fmt.Sprintf("Stopped: %d traded nothing.%s", w.Here, e.summary()))
		}
		if e.traded {
			// A round is a sale away from the port it first traded at;
			// a load carried from before sells for a round too. When
			// that port sold nothing (no load back: its product ran
			// low, stock.go), the sale at home ends the round instead.
			if e.home == 0 || w.Here != e.home {
				e.awaySold = sold(d)
				if e.awaySold {
					e.round++
				}
			} else if sold(d) && !e.awaySold {
				e.round++
			}
			if e.home == 0 {
				e.home = w.Here
			}
		}
	}
	switch {
	case e.stopped:
		return step{}, stopped("Stopped." + e.summary())
	case e.round >= e.rounds:
		return step{}, done("Done." + e.summary())
	case e.low != "" && e.traded:
		return step{}, done("Stopped: " + e.low + "." + e.summary()).because(ReasonLow)
	}
	here := w.Here
	if e.noBuy {
		return step{}, h.keeping()
	}
	if !e.traded && (here == e.p.Buy || here == e.p.Sell) {
		other := e.p.Buy + e.p.Sell - here
		// A load is bought only with turns for this trade, the sail and
		// the sale next door, all above the reserve.
		e.noBuy = h.short(2*h.cost(step{action: "trade"}) + h.cost(step{"move", map[string]any{"sector": other}}))
		// A port drained of the product: sell what is aboard, buy
		// nothing, and stop.
		e.low = h.pairLow(e.p, e.stopAt)
		if s, ok := e.dock(h); ok {
			return s, end{}
		}
		if e.low != "" {
			return step{}, done("Stopped: " + e.low + "." + e.summary()).because(ReasonLow)
		}
		if e.noBuy {
			return step{}, h.keeping()
		}
	}
	to := e.p.Buy
	switch {
	case here == e.p.Buy:
		to = e.p.Sell
	case here != e.p.Sell && hopsTo(h.hopsFrom(here), e.p.Sell) < hopsTo(h.hopsFrom(here), e.p.Buy):
		to = e.p.Sell // away from the pair: the nearer port first
	}
	// traded stays as it is until the move's done: a scan before the
	// warp asks again (with no done), and must not dock twice.
	return h.towards(to, &e.plotted)
}

// dock trades here: sells what this port buys and buys what the other
// port of the pair buys. ok is false when there's nothing to trade.
func (e *pairTrade) dock(h *helper) (step, bool) {
	w := h.w
	sell := map[string]any{}
	for _, prod := range world.Products {
		if w.Buys(w.Here, prod) && h.self.Cargo(prod) > 0 {
			sell[prod] = "all"
		}
	}
	carry := e.p.Product
	if w.Here == e.p.Sell {
		carry = e.p.Back
	}
	// The sale that ends the last round buys nothing: a load bought
	// then would never be sold, and would block the next pair trade.
	if e.noBuy || e.low != "" || len(sell) > 0 && (e.home == 0 || w.Here != e.home) && e.round+1 >= e.rounds {
		carry = ""
	}
	// The load back only while both ports have it to trade.
	if carry != "" && carry == e.p.Back && carry != e.p.Product &&
		(h.low(e.p.Sell, carry, e.stopAt) != "" || h.low(e.p.Buy, carry, e.stopAt) != "") {
		carry = ""
	}
	args := map[string]any{}
	if len(sell) > 0 {
		args["sell"] = sell
	}
	// With nothing to sell here and no hold free (a full load of what
	// this port sells, bought last time), there is nothing to do here:
	// the load sells next door.
	if carry != "" && (len(sell) > 0 || emptyHolds(h.self) != 0) {
		args["buy"] = map[string]any{carry: "max"}
	}
	if len(args) == 0 {
		return step{}, false
	}
	args["haggle"] = e.haggle
	return step{"trade", args}, true
}

func sold(d *events.Done) bool {
	for _, t := range d.Trades {
		if t.Side == "sell" && t.Quantity > 0 {
			return true
		}
	}
	return false
}

func (e *pairTrade) summary() string {
	s := fmt.Sprintf(" %d of %d rounds, %s cr", e.round, e.rounds, signed(e.profit))
	if e.exp > 0 {
		s += ", +" + num(e.exp) + " exp"
	}
	return s + "."
}
