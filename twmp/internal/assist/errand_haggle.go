package assist

import (
	"cmp"
	"fmt"
	"strings"

	"github.com/mrdon/twvault/internal/events"
)

// Auto-haggle (F15): the player docked and began trading by hand, and
// the port asks how many or names its price. One click finishes that
// product's trade with the haggle action ("exact", whatever the haggle
// setting: it is what the player asked for), and nothing more: the
// next product's question, or the command prompt, is the player's.

// asked keeps the port's question the game waits at, from the trade
// events of the turn (assist.go clears it with each turn).
func (h *helper) asked(t *events.Trade) {
	h.question = nil
	h.askedPrice(t)
	if h.prompt == events.PromptPortHaggle && (t.Step == events.TradeQuantity || t.Step == events.TradeOffer) {
		q := *t
		if p := h.lastAsked; q.Quantity == nil && p != nil && p.Product == q.Product && p.Side == q.Side {
			q.Quantity = p.Quantity // the amount agreed holds for the product's offers
		}
		h.lastAsked = &q
		h.question = &q
	}
}

// turn takes a turn's prompt. At a port's question an answer part typed
// (the prompt line runs on past the question: "...[20]? 4") makes
// Auto-haggle unsafe, as it would type after it; erased, the question
// is the player's again. The turn's trade events, which come after,
// set a new question.
func (h *helper) turn(hd *head) {
	h.prompt = hd.Prompt.Kind
	h.typing = events.PartAnswer(hd.Prompt.Line)
	q := cmp.Or(h.question, h.asking)
	h.question, h.asking = nil, nil
	if q == nil || hd.Prompt.Kind != events.PromptPortHaggle || hd.Keys == "" || strings.ContainsAny(hd.Keys, "\r\n") {
		return
	}
	if h.typing == "" {
		h.question = q
	} else {
		h.asking = q
	}
}

// atQuestion says whether Auto-haggle can run: the game waits at a
// port's question the player is answering, and no errand is running.
func (h *helper) atQuestion() bool {
	return h.start && h.errand == nil && h.prompt == events.PromptPortHaggle && h.question != nil && !h.wrecked
}

// haggleItem offers to finish the trade the port is asking about.
func (h *helper) haggleItem() Item {
	q := h.question
	what := product(q.Product)
	verb := "buy"
	if q.Side == "sell" {
		verb = "sell"
	}
	detail := fmt.Sprintf("%s %s", verb, what)
	if q.Default != nil {
		detail = fmt.Sprintf("%s %s %s", verb, num(*q.Default), what)
	}
	if q.Step == events.TradeOffer && q.Price != nil {
		asks := "asks"
		if q.Side == "sell" {
			asks = "offers"
		}
		n := ""
		if q.Quantity != nil {
			n = num(*q.Quantity) + " "
		}
		detail = fmt.Sprintf("%s %s%s, %s %s", verb, n, what, asks, num(int(*q.Price)))
	}
	return Item{ID: "autohaggle", Key: "1", Label: "Auto-haggle", Detail: detail,
		More: "Finish this product's trade for you: the most you can, haggled hard (best). The next product is yours again."}
}

// autoHaggle runs the haggle action once.
type autoHaggle struct {
	running
	mode  string
	tried bool // the action went once
}

func (*autoHaggle) label() string    { return "Haggling" }
func (*autoHaggle) progress() string { return "" }

func (e *autoHaggle) next(h *helper, d *events.Done) (step, end) {
	if d == nil {
		if e.tried { // the game refused "exact": again with "auto"
			e.mode = "auto"
		}
		e.tried = true
		return step{"haggle", map[string]any{"haggle": e.mode}}, end{}
	}
	switch {
	case d.Reason == events.ReasonWrongPrompt:
		return step{}, fail("The port isn't asking.")
	case !d.OK && len(d.Trades) == 0:
		return step{}, fail(failed(d))
	}
	t := &tradeHere{done: []dockTrades{{h.w.Here, d.Trades}}}
	t.exp = e.exp
	return step{}, done(t.summary()[1:])
}
