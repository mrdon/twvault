package tw103d

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/mrdon/twvault/internal/events"
)

// maxRetries is how many times a trade docks again for buys the
// credits did not cover.
const maxRetries = 3

// maxOffers is how many offers one product's haggling may take before
// the actor takes the port's price.
const maxOffers = 4

var products = []string{"fuel_ore", "organics", "equipment"}

// amount is how many of a product to trade: a number, or -1 for "max"
// and "all" (as many as the game allows).
type amount int

const most amount = -1

// trade docks (P, T) and answers every trade step.
type trade struct {
	st     *state
	buy    map[string]amount
	sell   map[string]amount
	haggle string // auto, hard, good, exact, none

	docked  bool
	retries int // docks again for buys the credits did not cover
	// tooMany is, per product, the amount whose price was more than the
	// credits, so a dock again asks for fewer.
	tooMany map[string]int
	offers  int // offers made for the product being traded
	// pastFinal: good bid past the port's final offer for the product
	// being traded; another final is taken.
	pastFinal bool
	asked     map[string]bool   // products a quantity was given for
	failed    map[string]string // products the port broke off, and why
	done      []events.TradeResult
	// redocked: docked again for the products the port broke off, which
	// then take the port's price (taken).
	redocked bool
	taken    map[string]bool
}

func newTrade(st *state, buy, sell json.RawMessage, haggle string) (events.Actor, error) {
	t := &trade{st: st, haggle: haggle, asked: map[string]bool{}, failed: map[string]string{},
		tooMany: map[string]int{}}
	var err error
	if t.buy, err = amounts(buy, "max"); err != nil {
		return nil, fmt.Errorf("buy: %v", err)
	}
	if t.sell, err = amounts(sell, "all"); err != nil {
		return nil, fmt.Errorf("sell: %v", err)
	}
	if t.haggle, err = haggleMode(haggle); err != nil {
		return nil, err
	}
	if len(t.buy) == 0 && len(t.sell) == 0 {
		return nil, fmt.Errorf("trade needs buy or sell")
	}
	return t, nil
}

// haggleMode reads a haggle argument: auto (the default), hard, good,
// exact or none. "best" is good's old name, still taken.
func haggleMode(haggle string) (string, error) {
	switch haggle {
	case "":
		return "auto", nil
	case "best":
		return "good", nil
	case "auto", "hard", "good", "exact", "none":
		return haggle, nil
	}
	return "", fmt.Errorf("haggle %q is not auto, hard, good, exact or none", haggle)
}

// amounts reads {"organics": 20, "fuel_ore": "max"}. word is the
// keyword for "as many as the game allows" ("max" or "all"; either is
// taken).
func amounts(raw json.RawMessage, word string) (map[string]amount, error) {
	out := map[string]amount{}
	if len(raw) == 0 || string(raw) == "null" {
		return out, nil
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("not an object of products")
	}
	for p, v := range m {
		if !slices.Contains(products, p) {
			return nil, fmt.Errorf("unknown product %q", p)
		}
		var n int
		var s string
		switch {
		case json.Unmarshal(v, &n) == nil && n >= 0:
			out[p] = amount(n)
		case json.Unmarshal(v, &s) == nil && (s == "max" || s == "all"):
			out[p] = most
		default:
			return nil, fmt.Errorf("%s: want a number or %q", p, word)
		}
	}
	return out, nil
}

func (t *trade) Start() []string { return []string{events.PromptCommand} }

func (t *trade) Step(tu *events.Turn, evs []events.Semantic) events.Step {
	if tu == nil {
		v := t.st.view
		if v == nil || v.Sector != t.st.sector || v.Port == nil || v.Port.Class < 1 || v.Port.Class > 8 {
			return fail(events.ReasonNoPort, "no trading port in this sector")
		}
		return keys("p")
	}
	if noticeOf(evs, "no_turns") != nil {
		return fail(events.ReasonNoTurns, "no turns left")
	}
	if noticeOf(evs, "busted") != nil {
		// A port that caught the player stealing may bust them again
		// for docking at all.
		return fail(events.ReasonBusted, "busted: the port remembers the player stealing here")
	}
	var last *events.Trade
	for _, e := range evs {
		tr, ok := e.(*events.Trade)
		if !ok {
			continue
		}
		last = tr
		switch tr.Step {
		case events.TradeDone:
			if tr.Quantity != nil && tr.Price != nil {
				t.done = append(t.done, events.TradeResult{Product: tr.Product, Side: tr.Side,
					Quantity: *tr.Quantity, Price: *tr.Price})
			}
		case events.TradeFailed:
			if _, ok := t.failed[tr.Product]; !ok {
				t.failed[tr.Product] = events.ReasonRefused
			}
		}
	}
	switch tu.Prompt.Kind {
	case events.PromptMenu:
		if !t.docked && strings.HasPrefix(strings.TrimSpace(tu.Prompt.Line), "Enter your choice") {
			t.docked = true
			return keys("t")
		}
	case events.PromptPause:
		return keys("\r")
	case events.PromptPortHaggle:
		if last == nil {
			break
		}
		switch last.Step {
		case events.TradeQuantity:
			t.offers, t.pastFinal = 0, false
			return keys(t.quantity(last))
		case events.TradeOffer:
			return keys(t.offer(last))
		}
	case events.PromptCommand:
		if t.docked {
			return t.end()
		}
	}
	return unexpected(tu)
}

// quantity answers how many to trade.
func (t *trade) quantity(q *events.Trade) string {
	want, ok := t.sell[q.Product]
	if q.Side == "buy" {
		want, ok = t.buy[q.Product]
	}
	if !ok || q.Default == nil {
		return "0\r"
	}
	n := *q.Default
	if want != most {
		n = min(n, int(want))
	}
	// The amount the game suggests can cost more than the player has,
	// and 1.03d then asks the same price over and over. With a price
	// paid here before, buy what the credits cover, with room for the
	// price to move.
	if q.Side == "buy" && q.Sector != nil && t.st.credits != nil {
		if p := t.st.prices[priceKey{*q.Sector, q.Product}]; p > 0 {
			n = min(n, int(float64(*t.st.credits)*0.9/p))
		}
		if m, ok := t.tooMany[q.Product]; ok {
			n = min(n, m-1)
		}
	}
	if n <= 0 {
		return "0\r"
	}
	t.asked[q.Product] = true
	return fmt.Sprint(n, "\r")
}

// offer answers the port's price.
func (t *trade) offer(o *events.Trade) string {
	t.offers++
	if o.Price == nil {
		return "\r"
	}
	p := *o.Price
	if o.Side == "buy" && o.Quantity != nil && *o.Quantity > 0 && o.Sector != nil {
		t.st.prices[priceKey{*o.Sector, o.Product}] = float64(p) / float64(*o.Quantity)
	}
	// More than the player has: taking it would be asked again
	// forever, and an offer of the credits, when far below the price,
	// only gets insults forever. 0 ends the haggling at once ("Nothing
	// in this universe is free, my friend.").
	if c := t.st.credits; o.Side == "buy" && c != nil && p > *c {
		t.failed[o.Product] = events.ReasonCredits
		if o.Quantity != nil {
			t.tooMany[o.Product] = *o.Quantity
		}
		return "0\r"
	}
	if t.taken[o.Product] {
		return "\r"
	}
	switch t.haggle {
	case "hard":
		return t.hard(o, p)
	case "good":
		return t.good(o, p)
	case "exact":
		return t.exact(o, p)
	}
	if t.haggle == "none" || o.Counter != nil || o.Final || t.offers > maxOffers {
		return "\r"
	}
	// Once, a few percent the player's way.
	if o.Side == "buy" {
		p = p * 95 / 100
	} else {
		p = p * 104 / 100
	}
	return fmt.Sprint(p, "\r")
}

// hard haggles as a patient player does: it opens 7% the player's way,
// a little short of what a 1.03d port takes after a few counters (seen:
// 9% under on a buy; 10% over on a sale ended the trade; rival seasons
// opening at 8% saw ports break off twice as often), and while the port
// counters it closes a third of the gap each time. It takes the port's
// price at its final offer, as an offer past that can end the trade.
func (t *trade) hard(o *events.Trade, p int64) string {
	if o.Final || t.offers > maxOffers {
		return "\r"
	}
	var next int64
	switch {
	case o.Counter == nil && o.Side == "buy":
		next = opening(p, 93)
	case o.Counter == nil:
		next = opening(p, 107)
	default:
		next = *o.Counter + (p-*o.Counter)/3
	}
	if next == p || (o.Counter != nil && next == *o.Counter) {
		return "\r"
	}
	return fmt.Sprint(next, "\r")
}

// opening is pct percent of the port's price. Truncating rounds a
// buy's bid the player's way, by under a unit: nothing on a big lot,
// but on a small one it bids past pct, and a port breaks off (measured
// December 2026: 1 Equipment at 72 or 73, good's 90% truncated to 64
// or 65, 11% under, broke off 3 times in 3). Past half a percent it
// rounds up instead. A sale's truncates toward the port already.
func opening(p, pct int64) int64 {
	b := p * pct / 100
	if pct < 100 && (p*pct-b*100)*2 > p {
		b++
	}
	return b
}

// goodSteps is how far good bids from the port's counter back toward
// its own refused bid (percent), counter by counter; the last repeats.
var goodSteps = []int64{80, 60, 45}

// goodFinal is how far good bids past a final offer toward its refused
// bid (percent).
const goodFinal = 20

// goodMaxOffers is how many offers good makes before it takes the price.
const goodMaxOffers = 9

// good (called best until exact beat it) haggles from what 1.03d
// ports were measured to do (December
// 2026, scratch universes; numbers in docs/events.md). A port takes any
// bid within a hidden limit, about 4-8% over its first price on a sale
// and 3-7% under on a buy, and each refused bid moves the limit toward
// the bid. A refused bid never ended the haggling before the port
// called its offer final (none of over 2,000); after that, one did
// every time. So good opens 10% the player's way (no port broke off at
// 10%; at 11-12% a fifth of buys did), then, while the port counters,
// bids 80%, 60%, then 45% of the way from its counter back to the bid
// it refused (45% was always within the limit). Past a final offer it
// bids only 20% of the way: 15-25% never broke off in 550 tries, 35%
// did 7% of the time.
func (t *trade) good(o *events.Trade, p int64) string {
	if o.Counter == nil {
		if t.offers > 1 {
			return "\r"
		}
		if o.Side == "buy" {
			return fmt.Sprint(opening(p, 90), "\r")
		}
		return fmt.Sprint(opening(p, 110), "\r")
	}
	if t.offers > goodMaxOffers {
		return "\r"
	}
	z := goodSteps[min(t.offers-2, len(goodSteps)-1)]
	if o.Final {
		if t.pastFinal {
			return "\r"
		}
		t.pastFinal, z = true, goodFinal
	}
	next := p + (*o.Counter-p)*z/100
	if next == p || next == *o.Counter {
		return "\r"
	}
	return fmt.Sprint(next, "\r")
}

// exact bids by the model of 1.03d's haggling (haggle_model.go), when
// the session showed this haggle from its first offer; as good does
// otherwise.
func (t *trade) exact(o *events.Trade, p int64) string {
	tk := &t.st.hag
	if tk.model != nil && tk.key.product == o.Product && tk.key.side == o.Side {
		if b, ok := tk.model.bid(p, o.Final); ok {
			if b == p {
				return "\r"
			}
			return fmt.Sprint(b, "\r")
		}
	}
	return t.good(o, p)
}

// end reports the dock, back at the command prompt.
func (t *trade) end() events.Step {
	// A buy the credits did not cover: the price is known now, so dock
	// again for what the credits buy. A smaller lot can cost more per
	// unit, so this may take more than once.
	if t.retries < maxRetries {
		again := map[string]amount{}
		for p, why := range t.failed {
			if why == events.ReasonCredits && t.buy[p] != 0 &&
				!slices.ContainsFunc(t.done, func(r events.TradeResult) bool { return r.Product == p }) {
				again[p] = t.buy[p]
			}
		}
		if len(again) > 0 {
			t.retries++
			t.docked = false
			t.buy, t.sell, t.asked, t.failed = again, map[string]amount{}, map[string]bool{}, map[string]string{}
			return keys("p")
		}
	}
	// A product the port broke off: dock again, once, and take its
	// price, so a bad bid never loses the trade. A break-off costs only
	// the dock's turn and the port's stock: 1.03d trades the lot as if
	// sold (a port buying up to 1,149 then bought up to 899, then 649
	// after a second; a prod session, December 2026), so the price is a
	// little worse; the haggling after it is as before.
	if !t.redocked {
		again := map[string]bool{}
		for p, why := range t.failed {
			if why == events.ReasonRefused && t.asked[p] &&
				!slices.ContainsFunc(t.done, func(r events.TradeResult) bool { return r.Product == p }) {
				again[p] = true
			}
		}
		if len(again) > 0 {
			t.redocked, t.taken, t.docked = true, again, false
			buy, sell := map[string]amount{}, map[string]amount{}
			for p := range again {
				if a, ok := t.buy[p]; ok {
					buy[p] = a
				}
				if a, ok := t.sell[p]; ok {
					sell[p] = a
				}
			}
			// asked stays: a product the port no longer asks about is
			// still missed.
			t.buy, t.sell = buy, sell
			return keys("p")
		}
	}
	var missed []string
	reason := events.ReasonRefused
	for _, p := range products {
		if !t.asked[p] {
			continue
		}
		traded := slices.ContainsFunc(t.done, func(r events.TradeResult) bool { return r.Product == p })
		if !traded {
			missed = append(missed, p)
			if t.failed[p] == events.ReasonCredits {
				reason = events.ReasonCredits
			}
		}
	}
	s := ok()
	if len(missed) > 0 {
		s = fail(reason, "not traded: "+strings.Join(missed, ", "))
	}
	s.Done.Trades = t.done
	return s
}
