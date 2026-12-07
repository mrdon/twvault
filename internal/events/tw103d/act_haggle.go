package tw103d

import (
	"cmp"
	"encoding/json"
	"fmt"

	"github.com/mrdon/twvault/internal/events"
)

// The haggle action finishes the trade of the one product a port is
// asking about, from the middle of trading the player started by hand:
// at its quantity question it answers the amount, then haggles the
// offers as the trade action does (the same modes, so "best" bids by
// the measured algorithm). It types nothing past that product's trade:
// the next product's question, or the command prompt, is the player's
// again.

func init() {
	moreActions["haggle"] = newHaggle
}

// haggle is the action. t answers the questions; product and side are
// the trade it finishes.
type haggle struct {
	st      *state
	t       *trade
	qty     *int // the amount to answer at a quantity question; nil: the game's suggestion
	product string
	side    string
	qty0    *int // the quantity agreed, as the port's offers said
}

func newHaggle(st *state, line []byte) (events.Actor, error) {
	var args struct {
		Haggle   string          `json:"haggle"`
		Quantity json.RawMessage `json:"quantity"`
	}
	if err := json.Unmarshal(line, &args); err != nil {
		return nil, fmt.Errorf("bad arguments: %v", err)
	}
	h := &haggle{st: st}
	if len(args.Quantity) > 0 && string(args.Quantity) != "null" {
		var n int
		if json.Unmarshal(args.Quantity, &n) != nil || n < 0 {
			return nil, fmt.Errorf("quantity: want a number")
		}
		h.qty = &n
	}
	mode, err := haggleMode(args.Haggle)
	if err != nil {
		return nil, err
	}
	// A trade actor, docked, with the one product set at the start: its
	// quantity and offer answers are the haggle's, its credit checks and
	// price memory included.
	h.t = &trade{st: st, haggle: mode, docked: true, buy: map[string]amount{}, sell: map[string]amount{},
		asked: map[string]bool{}, failed: map[string]string{}, tooMany: map[string]int{}}
	return h, nil
}

func (h *haggle) Start() []string { return []string{events.PromptPortHaggle} }

func (h *haggle) Step(tu *events.Turn, evs []events.Semantic) events.Step {
	if tu == nil {
		q := h.st.question
		if q == nil || h.st.prompt.Kind != events.PromptPortHaggle {
			return fail(events.ReasonWrongPrompt, "the port is not asking a quantity or an offer")
		}
		if a := events.PartAnswer(h.st.prompt.Line); a != "" {
			// Typing after it would make another number: "4" then "20".
			return fail(events.ReasonWrongPrompt, "an answer is part typed ("+a+"): finish or erase it first")
		}
		h.product, h.side, h.qty0 = q.Product, q.Side, q.Quantity
		want := most
		if h.qty != nil {
			want = amount(*h.qty)
		}
		if h.side == "buy" {
			h.t.buy[h.product] = want
		} else {
			h.t.sell[h.product] = want
		}
		h.t.asked[h.product] = true
		if q.Step == events.TradeOffer {
			return keys(h.firstOffer(q))
		}
		return keys(h.t.quantity(q))
	}
	var last *events.Trade
	for _, e := range evs {
		tr, ok := e.(*events.Trade)
		if !ok {
			continue
		}
		if tr.Product != h.product || tr.Side != h.side {
			// The port moved on to the next product: this one is over.
			return h.end()
		}
		if tr.Quantity != nil {
			h.qty0 = tr.Quantity
		}
		switch tr.Step {
		case events.TradeDone:
			// A sale is a sale even if this event lost the amount.
			if q := cmp.Or(tr.Quantity, h.qty0); q != nil && tr.Price != nil {
				h.t.done = append(h.t.done, events.TradeResult{Product: tr.Product, Side: tr.Side,
					Quantity: *q, Price: *tr.Price})
			}
			return h.end()
		case events.TradeFailed:
			if _, ok := h.t.failed[tr.Product]; !ok {
				h.t.failed[tr.Product] = events.ReasonRefused
			}
			return h.end()
		}
		last = tr
	}
	if tu.Prompt.Kind != events.PromptPortHaggle {
		if tu.Prompt.Kind == events.PromptCommand || tu.Prompt.Kind == events.PromptMenu {
			return h.end() // a quantity of 0 ends the dock
		}
		return unexpected(tu)
	}
	if last == nil {
		return unexpected(tu)
	}
	if last.Step == events.TradeQuantity {
		h.t.offers, h.t.pastFinal = 0, false
		return keys(h.t.quantity(last))
	}
	return keys(h.t.offer(last))
}

// firstOffer answers the offer the player left: a counter the player
// already made counts as the opening bid, so "best" goes on from it, no
// further than the 10% the player's way it opens with itself (a bid
// past the port's limit before its final offer moves the limit, but a
// wild one may be called an insult).
func (h *haggle) firstOffer(q *events.Trade) string {
	o := *q
	if o.Counter != nil && o.Price != nil {
		h.t.offers = 1
		p, c := *o.Price, *o.Counter
		if o.Side == "buy" {
			c = max(c, p*90/100)
		} else {
			c = min(c, p*110/100)
		}
		o.Counter = &c
	}
	return h.t.offer(&o)
}

// end reports the product's trade.
func (h *haggle) end() events.Step {
	s := ok()
	if len(h.t.done) == 0 {
		why := h.t.failed[h.product]
		switch why {
		case "":
			s = fail(events.ReasonRefused, "not traded: "+h.product)
		default:
			s = fail(why, "not traded: "+h.product)
		}
	}
	s.Done.Trades = h.t.done
	return s
}
