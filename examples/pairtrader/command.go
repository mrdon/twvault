package pairtrader

import (
	"fmt"

	"github.com/mrdon/twvault/internal/events"
)

// maxTries is how many docks in a row at a port may end without a trade
// (the port refused the haggling) before the bot gives up.
const maxTries = 3

// command decides what to do at the command prompt. Moving and trading
// are named actions (do): the runtime types their keys and haggles.
func (b *Bot) command() error {
	if b.Pair == nil {
		if b.Pair = findPair(b.known); b.Pair != nil {
			b.target = b.Pair.Buy
			b.Logf("pair: buy %s at %d, sell at %d", b.Pair.Product, b.Pair.Buy, b.Pair.Sell)
		}
	}
	switch {
	case b.sells >= b.Rounds:
		return b.leave("done")
	case b.status.Turns != nil && *b.status.Turns < 2:
		return b.leave("out of turns")
	case b.Pair == nil:
		// Explore: the nearest sector a warp leads to that has not been
		// seen.
		p := path(b.known, b.here, func(s int) bool { return b.known[s] == nil })
		if p == nil {
			return fmt.Errorf("nowhere left to explore and no pair found")
		}
		b.do("move", map[string]any{"sector": p[0]})
	case b.here != b.target:
		// The autopilot finds the way.
		b.do("move", map[string]any{"sector": b.target})
	case b.tries >= maxTries:
		return fmt.Errorf("%d docks at %d without a trade", b.tries, b.here)
	default:
		b.tries++
		if b.here == b.Pair.Buy {
			b.do("trade", map[string]any{"buy": map[string]any{b.Pair.Product: "max"}})
		} else {
			b.do("trade", map[string]any{"sell": map[string]any{b.Pair.Product: "all"}})
		}
	}
	return nil
}

// finished takes an action's done event.
func (b *Bot) finished(d *events.Done) error {
	if d.Sector != nil {
		b.here = *d.Sector
	}
	switch {
	case d.Reason == events.ReasonNoTurns:
		b.outOfTurns = true
	case d.Action == "trade":
		b.afterDock(d)
	case !d.OK:
		return fmt.Errorf("%s failed: %s (%s)", d.Action, d.Reason, d.Error)
	}
	return nil
}

// afterDock moves the target on once the dock traded the product.
func (b *Bot) afterDock(d *events.Done) {
	for _, t := range d.Trades {
		if t.Product != b.Pair.Product {
			continue
		}
		switch {
		case b.here == b.Pair.Buy && t.Side == "buy":
			b.target, b.tries = b.Pair.Sell, 0
		case b.here == b.Pair.Sell && t.Side == "sell":
			b.target, b.tries = b.Pair.Buy, 0
			b.sells++
		}
	}
}

// leave quits the game.
func (b *Bot) leave(why string) error {
	b.Logf("quitting: %s", why)
	b.quit = true
	b.say("q", events.PromptCommand)
	return nil
}
