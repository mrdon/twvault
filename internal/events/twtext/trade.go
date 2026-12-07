package twtext

import (
	"regexp"
	"slices"
	"strings"

	"github.com/mrdon/twvault/internal/events"
)

// Port trading as 1.03d prints it. The wording is from the program's
// strings (TW2002.OVR) and checked against captured sessions.
var (
	// "We are selling up to 1760.  You have 0 in your holds."
	upToRe = regexp.MustCompile(`^We are (buying|selling) up to ([\d,]+)\.\s+You have ([\d,]+) in your holds\.$`)
	// "How many holds of Organics do you want to buy [8]?"
	holdsQRe = regexp.MustCompile(`^How many holds of (.+?) do you want to (buy|sell) \[([\d,]+)\]\?`)
	agreedRe = regexp.MustCompile(`^Agreed, ([\d,]+) units\.$`)
	// "We'll sell them for 264 credits." or "Our final offer is 1,348 credits."
	priceRe     = regexp.MustCompile(`^(?:We'll (?:buy|sell) them for|Our (final) offer is) ([\d,]+) credits\.$`)
	yourOfferRe = regexp.MustCompile(`^Your offer \[([\d,]+)\] \?`)
	// "For your great trading you receive 2 experience point(s)."
	tradeExpRe = regexp.MustCompile(`^For your \w+ trading you receive ([\d,]+) experience point`)
	// Lines about the player, not the port's words.
	tradeSkipRe = regexp.MustCompile(`^(You have [\d,]+ credits and |You have been promoted to )`)
	digitsRe    = regexp.MustCompile(`\d+`)
)

// tradeRefusals are what a port says when it breaks off haggling: the
// final offer refused, nothing offered, and its replies to a counter-offer
// it finds insulting (too high when it buys, too low when it sells).
var tradeRefusals = []string{
	"We're not interested.",
	"Nothing in this universe is free, my friend.",
	"HA!  You think me a fool?  Thats insane!  Get out of here!",
	"Get lost creep, that junk isn't worth half that much!",
	"I think you'd better leave if you value your life!",
	"Swine, go peddle your wares somewhere else, you make me sick.",
	"I see you are as stupid as you look, get lost...",
	"These are not free!  Get lost...",
	"Thief!  I will not do business with you.",
	"HA!  You crack me up.  Now get lost.",
	"When you want to make me a real offer, drop back by.",
	"How have you survived this long?  Get lost, I'm not interested.",
}

// Trades follows port trading across turns: an answer and the port's
// reply to it come in different turns.
type Trades struct {
	port          string
	product, side string
	available     *int
	onBoard       *int
	quantity      *int
	price         int64  // the port's last price
	final         bool   // and it was its final offer
	await         string // the step whose answer the next turn holds
	// typed is an answer begun in turns before: a player who pauses
	// mid-answer has the echo so far cut as a turn of its own
	// (events.EchoTimeout).
	typed string
}

// Turn returns the trade steps in a turn: keys is what the player typed
// (the answer to the last step), text what the game printed.
func (h *Trades) Turn(keys, text string) []*events.Trade {
	if h.await != "" && !strings.ContainsAny(keys, "\r\n") {
		// Only part of the answer: nothing is settled until Enter.
		h.typed = edit(h.typed, keys)
		return nil
	}
	keys, h.typed = edit(h.typed, keys), ""
	var out []*events.Trade
	ls := lines(text)
	var answer *int64
	if h.await != "" {
		if m := digitsRe.FindString(keys); m != "" {
			n, _ := atoi(m)
			answer = events.Ptr(int64(n))
		}
		ls = ls[min(1, len(ls)):] // the answer's echo
	}
	var said []string
	exp := (*int)(nil)
	// answering: this turn holds the answer to an offer, not yet settled.
	answering := h.await == events.TradeOffer
	// The answer to an offer is settled by what follows: another offer,
	// or else the trade is over.
	settle := func() {
		if !answering {
			return
		}
		answering = false
		t := h.step(events.TradeDone)
		t.Counter, t.Experience = answer, exp
		t.Price = events.Ptr(h.price)
		if answer != nil {
			t.Price = answer
		}
		for _, l := range said {
			if slices.Contains(tradeRefusals, l) {
				t.Step, t.Experience = events.TradeFailed, nil
				t.Price = events.Ptr(h.price)
			}
		}
		t.Text = strings.Join(said, "\n")
		out = append(out, t)
		h.await, h.quantity, said = "", nil, nil
	}
	for _, raw := range ls {
		l := strings.TrimSpace(raw)
		if m := commerceRe.FindStringSubmatch(l); m != nil {
			*h = Trades{port: m[1]}
			continue
		}
		if m := upToRe.FindStringSubmatch(l); m != nil {
			settle()
			h.side = "sell"
			if m[1] == "selling" {
				h.side = "buy"
			}
			a, _ := atoi(m[2])
			o, _ := atoi(m[3])
			h.available, h.onBoard = &a, &o
			continue
		}
		if m := holdsQRe.FindStringSubmatch(l); m != nil {
			settle()
			h.product, h.side = productName(m[1]), m[2]
			t := h.step(events.TradeQuantity)
			t.Available, t.OnBoard = h.available, h.onBoard
			if n, ok := atoi(m[3]); ok {
				t.Default = &n
			}
			if h.await == events.TradeQuantity {
				t.Text = strings.Join(said, "\n")
			}
			out = append(out, t)
			h.await, h.quantity, said = events.TradeQuantity, nil, nil
			continue
		}
		if m := agreedRe.FindStringSubmatch(l); m != nil {
			n, _ := atoi(m[1])
			h.quantity, said = &n, nil
			continue
		}
		if m := priceRe.FindStringSubmatch(l); m != nil {
			n, _ := atoi(m[2])
			h.price, h.final = int64(n), m[1] != ""
			continue
		}
		if m := yourOfferRe.FindStringSubmatch(l); m != nil {
			t := h.step(events.TradeOffer)
			n, _ := atoi(m[1])
			h.price = int64(n)
			t.Price, t.Final = events.Ptr(h.price), h.final
			if answering {
				t.Counter, answering = answer, false
			}
			t.Text = strings.Join(said, "\n")
			out = append(out, t)
			h.await, said = events.TradeOffer, nil
			continue
		}
		if strings.HasPrefix(l, "Command [") {
			settle()
			h.await = ""
			continue
		}
		if m := tradeExpRe.FindStringSubmatch(l); m != nil {
			n, _ := atoi(m[1])
			exp = &n
			continue
		}
		if l == "" || tradeSkipRe.MatchString(l) || h.await == "" {
			continue
		}
		said = append(said, l)
	}
	settle()
	return out
}

// step starts an event for the product being traded.
func (h *Trades) step(step string) *events.Trade {
	t := &events.Trade{Step: step, Product: h.product, Side: h.side, Port: h.port,
		Quantity: h.quantity}
	t.Source = events.SourceText
	return t
}

// productName is the schema's name for a product as the game names it.
func productName(s string) string {
	if p, ok := products[s]; ok {
		return p
	}
	return strings.ReplaceAll(strings.ToLower(s), " ", "_")
}

// edit is an answer line after keys are typed at its end, backspaces
// rubbing out.
func edit(line, keys string) string {
	b := []byte(line)
	for i := 0; i < len(keys); i++ {
		switch c := keys[i]; c {
		case '\b', 0x7f:
			if len(b) > 0 {
				b = b[:len(b)-1]
			}
		default:
			b = append(b, c)
		}
	}
	return string(b)
}
