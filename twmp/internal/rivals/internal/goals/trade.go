// Package goals holds what rivals work at, one file per goal. Each goal
// speaks only named actions (docs/events.md) through agent.Rival.
package goals

import (
	"context"
	"errors"
	"fmt"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/knobs"
	"strings"

	"github.com/mrdon/twvault/internal/events"

	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
)

// knobs.K.MaxTries is how many docks in a row at a pair's port may go without a
// trade before the pair is dropped.

// Trade explores until it knows a pair of adjacent ports, then trades
// back and forth between them, moving to a better pair when the one it
// works runs low (pairs.go). It never finishes on its own: the brain
// ends it when the day's budget is spent.
type Trade struct {
	// Until ends the goal, checked after each sale at the far port.
	Until func(*agent.Rival) bool
	// Urgent ends the goal at once, checked before every step: for
	// what can't wait for the next sale, like parking before the turns
	// run out (park.go).
	Urgent func(*agent.Rival) bool

	pair     *world.Pair
	target   int
	unload   int // a port to sell stuck cargo at first, 0 if none
	tries    int
	explored int // steps spent exploring today
	probes   int // probes sent since the last pair was chosen
	done     bool
	scraps   bool         // every pair is drained: take small loads (pairs.go)
	asked    map[int]bool // ports the computer reported on today
}

// Before choosing a pair, a rival explores until it knows
// knobs.K.PairsWanted (or has spent knobs.K.ExploreMoves looking).

func (*Trade) Name() string { return "trade" }

func (g *Trade) Step(ctx context.Context, r *agent.Rival) (agent.Status, error) {
	w := r.W
	if g.done {
		g.done = false
		return agent.Done, nil
	}
	if g.Urgent != nil && g.Urgent(r) {
		return agent.Done, nil
	}
	if g.pair == nil && (!g.ready(r) || !g.choose(ctx, r, true)) {
		ok, err := explore(ctx, r, &g.probes)
		if !ok && g.choose(ctx, r, false) {
			return agent.Running, nil
		}
		if !ok && !g.scraps {
			g.scraps = true
			r.Logf("trade: nothing left to explore and no fair pair: taking small loads")
			return agent.Running, nil
		}
		if !ok {
			r.Logf("trade: nothing left to explore and no pair")
			return agent.Done, nil
		}
		g.explored++
		// Errands wait for no pair: a day spent exploring checked none,
		// and a warlord went to bed with 330,000 aboard (taxed, and its
		// shop and claim trips not made).
		if err == nil && g.Until != nil && g.Until(r) {
			g.done = true
		}
		return agent.Running, err
	}
	if w.Unsafe(g.pair.Buy) || w.Unsafe(g.pair.Sell) {
		g.drop(r, "unsafe") // danger seen there since it was chosen
		return agent.Running, nil
	}
	to := g.target
	if g.unload != 0 {
		to = g.unload
	}
	if w.Here != to {
		_, err := r.Do(ctx, "move", map[string]any{"sector": to})
		if agent.NoRoute(err) {
			if g.unload != 0 {
				g.unload = 0 // the cargo waits for another buyer
			} else {
				g.drop(r, "no route") // walled off by avoided sectors
			}
			return agent.Running, nil
		}
		return agent.Running, err
	}
	if g.unload != 0 {
		g.unload = 0
		_, err := g.trade(ctx, r, nil)
		return agent.Running, ignoreFailed(err)
	}
	return agent.Running, g.dock(ctx, r)
}

// usable lists the known pairs not resting, best first.
func usable(w *world.World) []world.Pair {
	var out []world.Pair
	for _, p := range w.Pairs() {
		if !w.Resting(p) {
			out = append(out, p)
		}
	}
	return out
}

// ready says whether to choose a pair now rather than explore more.
func (g *Trade) ready(r *agent.Rival) bool {
	if g.explored < exploreFirst(r) {
		return false
	}
	if r.W.LastPair != nil && !r.W.Resting(*r.W.LastPair) {
		return true
	}
	return len(usable(r.W)) >= pairsWanted(r) || g.explored >= exploreMoves(r)
}

// trade docks here: sells every product aboard the port buys (cargo
// left from another pair included) and buys what buy says.
func (g *Trade) trade(ctx context.Context, r *agent.Rival, buy map[string]any) (*events.Done, error) {
	sell := map[string]any{}
	for _, prod := range world.Products {
		if r.W.Buys(r.W.Here, prod) && (r.W.Status.Cargo == nil || r.W.Cargo(prod) > 0) {
			sell[prod] = "all"
		}
	}
	// Asking to sell what isn't aboard is harmless (the port never
	// offers to buy it, so the action doesn't count it as refused), but
	// a dock with nothing to trade wastes a turn.
	args := map[string]any{}
	h := []string{"auto", "none", "hard"}[knobs.K.Haggle]
	if h == "hard" && g.tries > 0 {
		h = "auto" // the port broke off last time: haggle gently
	}
	if h != "auto" {
		args["haggle"] = h
	}
	if len(sell) > 0 {
		args["sell"] = sell
	}
	if len(buy) > 0 {
		args["buy"] = buy
	}
	if len(sell) == 0 && len(buy) == 0 {
		return nil, nil
	}
	d, err := r.Do(ctx, "trade", args)
	if d != nil {
		r.Logf("trade: dock %d: %s; port %s; turns %d; holds %d", r.W.Here, tradesText(d.Trades), reportText(r.W.Ports[r.W.Here]), r.W.Turns(), r.W.Holds())
	}
	return d, err
}

func ignoreFailed(err error) error {
	var f *agent.Failed
	if errors.As(err, &f) {
		return nil
	}
	return err
}

// dock trades at the pair's port the ship is at: sells what this port
// buys, and buys what the other port takes. At the far port, before
// buying the load back, it checks whether another pair now pays
// clearly better, and if so leaves with empty holds.
func (g *Trade) dock(ctx context.Context, r *agent.Rival) error {
	p := g.pair
	w := r.W
	prod, next := p.Product, p.Sell
	if g.target == p.Sell {
		prod, next = p.Back, p.Buy
	}
	leaving := g.target == p.Sell && g.better(r)
	buy := map[string]any{}
	if prod != "" && !leaving {
		// No more than the other port takes: the rest would ride
		// back and forth unsold. With a floor, nor more than this
		// port has above it.
		n := w.Stock(next, prod).Above(knobs.K.PortFloor)
		if knobs.K.PortFloor > 0 {
			n = min(n, w.Stock(w.Here, prod).Above(knobs.K.PortFloor))
		}
		if n < w.Holds() {
			buy[prod] = n
		} else {
			buy[prod] = "max"
		}
	}
	d, err := g.trade(ctx, r, buy)
	if ierr := ignoreFailed(err); ierr != nil {
		return ierr
	}
	if leaving {
		r.Logf("trade: leaving pair %d -> %d for a better one", p.Buy, p.Sell)
		g.pair = nil
		g.done = g.Until != nil && g.Until(r)
		return nil
	}
	// A load aboard (bought here, or still aboard from before) goes to
	// the other port even when this dock traded little.
	if d != nil && (g.worthIt(r, d.Trades) || prod != "" && w.Cargo(prod) >= g.least(w)) {
		g.tries = 0
		atSell := g.target == p.Sell
		g.target = map[bool]int{true: p.Sell, false: p.Buy}[g.target == p.Buy]
		if atSell && g.Until != nil && g.Until(r) {
			g.done = true
		}
		return nil
	}
	// The port's report, fresh from docking, says whether a port has
	// run out of what the pair needs: then no second dock helps. The
	// pair isn't rested: its ports' reports rank it low until they
	// regrow.
	if _, units, _ := trip(w, *p); units < g.least(w) {
		r.Logf("trade: leaving pair %d -> %d: the ports ran low", p.Buy, p.Sell)
		g.pair, w.LastPair = nil, nil
		return nil
	}
	g.tries++
	if g.tries >= knobs.K.MaxTries {
		g.drop(r, fmt.Sprintf("%d docks without a trade", g.tries))
	}
	return nil // a refused dock is the market, not a failure
}

// worthIt says whether a dock's trades were a fair load: a port nearly
// drained (by this rival or another) trades only a few units.
func (g *Trade) worthIt(r *agent.Rival, trades []events.TradeResult) bool {
	most := 0
	for _, t := range trades {
		most = max(most, t.Quantity)
	}
	return most > 0 && most >= min(fair(r.W), g.least(r.W))
}

func (g *Trade) drop(r *agent.Rival, why string) {
	r.W.Drop(*g.pair)
	r.Logf("trade: dropping pair %d -> %d: %s", g.pair.Buy, g.pair.Sell, why)
	g.pair = nil
}

// tradesText and reportText put a dock in the season log, so a reader
// can follow what each dock earned and what the port had left.
func tradesText(ts []events.TradeResult) string {
	if len(ts) == 0 {
		return "nothing"
	}
	var b strings.Builder
	for i, t := range ts {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(&b, "%s %d %s for %d", t.Side, t.Quantity, t.Product, t.Price)
	}
	return b.String()
}

func reportText(p *world.PortInfo) string {
	if p == nil || len(p.Report) == 0 {
		return "?"
	}
	var b strings.Builder
	for i, pr := range p.Report {
		if i > 0 {
			b.WriteString(" ")
		}
		fmt.Fprintf(&b, "%s:%s:%d:%d%%", pr.Product, pr.Status[:1], pr.Amount, pr.Percent)
	}
	return b.String()
}
