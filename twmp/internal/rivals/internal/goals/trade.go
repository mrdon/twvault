// Package goals holds what rivals work at, one file per goal. Each goal
// speaks only named actions (docs/events.md) through agent.Rival.
package goals

import (
	"context"
	"errors"
	"fmt"

	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
)

// maxTries is how many docks in a row at a pair's port may go without a
// trade before the pair is dropped.
const maxTries = 3

// Trade explores until it knows a pair of adjacent ports, then trades
// back and forth between them. It never finishes on its own: the brain
// ends it when the day's budget is spent.
type Trade struct {
	pair    *world.Pair
	target  int
	tries   int
	dropped map[world.Pair]bool
}

func (*Trade) Name() string { return "trade" }

func (g *Trade) Step(ctx context.Context, r *agent.Rival) (agent.Status, error) {
	w := r.W
	if g.pair == nil && !g.choose(r) {
		p := w.Path(func(s int) bool { return !w.Seen(s) })
		if p == nil {
			r.Logf("trade: nothing left to explore and no pair")
			return agent.Done, nil
		}
		_, err := r.Do(ctx, "move", map[string]any{"sector": p[0]})
		return agent.Running, err
	}
	if w.Here != g.target {
		_, err := r.Do(ctx, "move", map[string]any{"sector": g.target})
		return agent.Running, err
	}
	return agent.Running, g.dock(ctx, r)
}

// choose picks the best pair not yet dropped.
func (g *Trade) choose(r *agent.Rival) bool {
	for _, p := range r.W.Pairs() {
		if !g.dropped[p] {
			g.pair, g.target, g.tries = &p, p.Buy, 0
			r.Logf("trade: pair %d -> %d (%s, back %q)", p.Buy, p.Sell, p.Product, p.Back)
			return true
		}
	}
	return false
}

// dock trades at the pair's port the ship is at: sells what this port
// buys, buys what to carry to the other.
func (g *Trade) dock(ctx context.Context, r *agent.Rival) error {
	p := g.pair
	sell, buy := map[string]any{}, map[string]any{}
	if g.target == p.Buy {
		buy[p.Product] = "max"
		if p.Back != "" {
			sell[p.Back] = "all"
		}
	} else {
		sell[p.Product] = "all"
		if p.Back != "" {
			buy[p.Back] = "max"
		}
	}
	// Asking to sell what isn't aboard is harmless: the port never
	// offers to buy it, so the action doesn't count it as refused.
	args := map[string]any{}
	if len(sell) > 0 {
		args["sell"] = sell
	}
	if len(buy) > 0 {
		args["buy"] = buy
	}
	d, err := r.Do(ctx, "trade", args)
	var f *agent.Failed
	if err != nil && !errors.As(err, &f) {
		return err
	}
	if d != nil && len(d.Trades) > 0 {
		g.tries = 0
		g.target = map[bool]int{true: p.Sell, false: p.Buy}[g.target == p.Buy]
		return nil
	}
	g.tries++
	if g.tries >= maxTries {
		g.drop(r, fmt.Sprintf("%d docks without a trade", g.tries))
	}
	return nil // a refused dock is the market, not a failure
}

func (g *Trade) drop(r *agent.Rival, why string) {
	if g.dropped == nil {
		g.dropped = map[world.Pair]bool{}
	}
	g.dropped[*g.pair] = true
	r.Logf("trade: dropping pair %d -> %d: %s", g.pair.Buy, g.pair.Sell, why)
	g.pair = nil
}
