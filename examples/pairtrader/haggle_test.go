package pairtrader

import (
	"encoding/json"
	"testing"

	"github.com/mrdon/twvault/internal/events"
)

// The port's first offer for the amount the game suggested can cost more
// than the player has. 1.03d then says "You only have 300 credits!" and
// asks again, forever if the bot keeps taking the price. Seen in a real
// run (TestPairTrade103d timing out): equipment, 5 holds for 369, with
// 300 credits.
func TestHaggleOverCredits(t *testing.T) {
	var sent []string
	b := &Bot{Pair: &Pair{Buy: 209, Sell: 677, Product: "equipment"}, here: 209,
		send: func(line []byte) {
			var s events.Send
			json.Unmarshal(line, &s)
			sent = append(sent, s.Keys)
		}}
	b.status.Credits = events.Ptr(int64(300))
	offer := &events.Trade{Step: events.TradeOffer, Product: "equipment", Side: "buy",
		Quantity: events.Ptr(5), Price: events.Ptr(int64(369)), Text: "You only have 300 credits!"}

	// Taking the price would be refused: offer what the player has,
	// also after a counter, so the port breaks off.
	for _, counter := range []*int64{nil, events.Ptr(int64(300))} {
		offer.Counter = counter
		b.trade = offer
		if err := b.haggle(); err != nil {
			t.Fatal(err)
		}
		if got := sent[len(sent)-1]; got != "300\r" {
			t.Errorf("counter %v: sent %q, want 300\\r", counter, got)
		}
	}

	// Next dock: ask for what the credits buy at that price, with room
	// for it to move: 300*0.9/73.8 is 3.
	b.trade = &events.Trade{Step: events.TradeQuantity, Product: "equipment", Side: "buy",
		Default: events.Ptr(5)}
	if err := b.haggle(); err != nil {
		t.Fatal(err)
	}
	if got := sent[len(sent)-1]; got != "3\r" {
		t.Errorf("quantity: sent %q, want 3\\r", got)
	}

	// With credits enough, the game's suggestion stands.
	b.status.Credits = events.Ptr(int64(5000))
	if err := b.haggle(); err != nil {
		t.Fatal(err)
	}
	if got := sent[len(sent)-1]; got != "\r" {
		t.Errorf("quantity with credits: sent %q, want Enter", got)
	}
}
