package pairtrader

import (
	"fmt"

	"github.com/mrdon/twvault/internal/events"
)

// maxTries is how many docks in a row at a port may end without a trade
// (the port refused the haggling) before the bot gives up.
const maxTries = 3

// haggle answers a trade step.
func (b *Bot) haggle() error {
	t := b.trade
	if t == nil {
		return fmt.Errorf("a port_haggle prompt without a trade event")
	}
	side := "buy"
	if b.here == b.Pair.Sell {
		side = "sell"
	}
	switch t.Step {
	case events.TradeQuantity:
		if t.Product == b.Pair.Product && t.Side == side {
			b.say(b.quantity(t), events.PromptPortHaggle)
		} else {
			b.say("0\r", events.PromptPortHaggle)
		}
	case events.TradeOffer:
		if t.Side == "buy" && t.Quantity != nil && *t.Quantity > 0 {
			b.unit = float64(*t.Price) / float64(*t.Quantity)
		}
		// The game's suggested amount can cost more than the player
		// has; the port then asks again and again. Offer what there is
		// until it breaks off, and buy fewer next time (quantity).
		if c := b.status.Credits; t.Side == "buy" && c != nil && *t.Price > *c {
			b.say(fmt.Sprint(*c, "\r"), events.PromptPortHaggle)
			break
		}
		// Haggle once, a few percent the player's way, then take what
		// the port comes back with.
		if t.Counter != nil {
			b.say("\r", events.PromptPortHaggle)
			break
		}
		p := *t.Price
		if t.Side == "buy" {
			p = p * 95 / 100
		} else {
			p = p * 104 / 100
		}
		b.say(fmt.Sprint(p, "\r"), events.PromptPortHaggle)
	default:
		return fmt.Errorf("a port_haggle prompt after a %s trade step", t.Step)
	}
	return nil
}

// quantity answers how many to trade: the most the game allows (Enter),
// unless buying that many at the last price seen would cost more than
// the player has.
func (b *Bot) quantity(t *events.Trade) string {
	c := b.status.Credits
	if t.Side != "buy" || b.unit <= 0 || c == nil || t.Default == nil {
		return "\r"
	}
	n := int(float64(*c) * 0.9 / b.unit) // room for the price to move
	if n >= *t.Default {
		return "\r"
	}
	return fmt.Sprint(max(n, 0), "\r")
}

// command decides what to do at the command prompt.
func (b *Bot) command() error {
	for _, n := range b.notices {
		if n.Kind == "no_turns" {
			return b.leave("out of turns")
		}
	}
	if b.docked {
		b.docked = false
		b.afterDock()
	}
	if b.sells >= b.Rounds {
		return b.leave("done")
	}
	if b.status.Turns != nil && *b.status.Turns < 2 {
		return b.leave("out of turns")
	}
	if b.Pair == nil {
		if b.Pair = findPair(b.known); b.Pair != nil {
			b.target = b.Pair.Buy
			b.Logf("pair: buy %s at %d, sell at %d", b.Pair.Product, b.Pair.Buy, b.Pair.Sell)
		}
	}
	if b.Pair == nil {
		// Explore: the nearest sector a warp leads to that has not been
		// seen.
		p := path(b.known, b.here, func(s int) bool { return b.known[s] == nil })
		if p == nil {
			return fmt.Errorf("nowhere left to explore and no pair found")
		}
		return b.move(p[0])
	}
	if b.here != b.target {
		p := path(b.known, b.here, func(s int) bool { return s == b.target })
		if p == nil {
			return fmt.Errorf("no known way to sector %d", b.target)
		}
		return b.move(p[0])
	}
	if b.tries >= maxTries {
		return fmt.Errorf("%d docks at %d without a trade", b.tries, b.here)
	}
	b.tries++
	b.docked = true
	b.say("p", events.PromptCommand)
	return nil
}

// afterDock moves the target on once the dock traded the product.
func (b *Bot) afterDock() {
	if len(b.Done) == 0 {
		return
	}
	last := b.Done[len(b.Done)-1]
	if last.Product != b.Pair.Product || last.Sector == nil || *last.Sector != b.here {
		return
	}
	switch {
	case b.here == b.Pair.Buy && last.Side == "buy":
		b.target, b.tries = b.Pair.Sell, 0
	case b.here == b.Pair.Sell && last.Side == "sell":
		b.target, b.tries = b.Pair.Buy, 0
		b.sells++
	}
}

// move warps to an adjacent sector: M, then the sector at its prompt.
func (b *Bot) move(to int) error {
	b.moving = to
	b.say("m", events.PromptCommand)
	return nil
}

// leave quits the game.
func (b *Bot) leave(why string) error {
	b.Logf("quitting: %s", why)
	b.quit = true
	b.say("q", events.PromptCommand)
	return nil
}
