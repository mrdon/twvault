package tw103d

import (
	"testing"

	"github.com/mrdon/twvault/internal/events"
)

// The port's first offer for the amount the game suggested can cost more
// than the player has. 1.03d then says "You only have 300 credits!" and
// asks again, forever if the price is taken. Seen in a real run of the
// pair trader: equipment, 5 holds for 369, with 300 credits.
func TestTradeOverCredits(t *testing.T) {
	a := newActions()
	a.st.credits = events.Ptr(int64(300))
	a.st.sector = 209
	a.st.view = &events.Sector{SectorView: events.SectorView{Sector: 209,
		Port: &events.PortSummary{Name: "X", Class: 2, Trade: "BSB"}}}
	act, err := a.New("trade", []byte(`{"buy":{"equipment":"max"}}`))
	if err != nil {
		t.Fatal(err)
	}
	tr := act.(*trade)
	tr.docked = true
	sector := events.Ptr(209)
	offer := &events.Trade{Step: events.TradeOffer, Product: "equipment", Side: "buy", Sector: sector,
		Quantity: events.Ptr(5), Price: events.Ptr(int64(369)), Text: "You only have 300 credits!"}

	// Taking the price would be refused: offer what the player has,
	// also after a counter, so the port breaks off.
	for _, counter := range []*int64{nil, events.Ptr(int64(300))} {
		offer.Counter = counter
		if got := tr.offer(offer); got != "300\r" {
			t.Errorf("counter %v: sent %q, want 300\\r", counter, got)
		}
	}

	// Next dock: ask for what the credits buy at that price, with room
	// for it to move: 300*0.9/73.8 is 3.
	q := &events.Trade{Step: events.TradeQuantity, Product: "equipment", Side: "buy", Sector: sector,
		Default: events.Ptr(5)}
	if got := tr.quantity(q); got != "3\r" {
		t.Errorf("quantity: sent %q, want 3\\r", got)
	}

	// With credits enough, the game's suggestion stands.
	a.st.credits = events.Ptr(int64(5000))
	if got := tr.quantity(q); got != "5\r" {
		t.Errorf("quantity with credits: sent %q, want 5\\r", got)
	}

	// The dock ends without the buy: it docks again, once, for it.
	if s := tr.end(); s.Keys != "p" || s.Done != nil {
		t.Errorf("end after a buy the credits did not cover: %+v", s)
	}
	tr.asked["equipment"] = true
	tr.failed["equipment"] = events.ReasonCredits
	if s := tr.end(); s.Done == nil || s.Done.Reason != events.ReasonCredits {
		t.Errorf("end after the second dock: %+v", s)
	}
}
