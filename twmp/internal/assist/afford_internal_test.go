package assist

import (
	"testing"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/world"
)

// QA (low/medium): 6 credits, Fuel Ore asked at 7: not affordable. The
// game sizes the most you can buy at its asking price, so the haggle
// isn't counted on.
func TestAffordableAtAskingPrice(t *testing.T) {
	h := &helper{w: world.New(), self: world.New()}
	st := []byte(`{"type":"status","sector":2,"credits":6}`)
	h.w.Apply(events.TypeStatus, st)
	h.self.Apply(events.TypeStatus, st)
	if !h.affordable(2, "fuel_ore") {
		t.Fatal("6 credits refused before any price was seen") // estimate: 5 at a full port
	}
	two, q, price := 2, 1, int64(7)
	h.askedPrice(&events.Trade{Step: events.TradeOffer, Side: "buy", Product: "fuel_ore", Sector: &two,
		Quantity: &q, Price: &price})
	if h.affordable(2, "fuel_ore") {
		t.Fatal("6 credits buy Fuel Ore asked at 7")
	}
	// 3 units for 20: 7 a unit, rounded up.
	q, price = 3, 20
	h.askedPrice(&events.Trade{Step: events.TradeOffer, Side: "buy", Product: "fuel_ore", Sector: &two,
		Quantity: &q, Price: &price})
	if h.unitPrice(2, "fuel_ore") != 7 {
		t.Fatalf("unit %d", h.unitPrice(2, "fuel_ore"))
	}
}

// The game's planets per sector caps what unseen planets may explain.
func TestExplainsCap(t *testing.T) {
	h := &helper{w: world.New(), self: world.New()}
	for _, c := range []struct {
		density int
		ok      bool
	}{{100, true}, {600, true}, {1100, true}, {1101, true}, {1600, false}, {8601, false}, {105, false}} {
		if ok, _ := h.explains(336, c.density); ok != c.ok {
			t.Errorf("density %d: explained %v", c.density, ok)
		}
	}
	h.nb.MaxPlanets = 1
	if ok, _ := h.explains(336, 1100); ok {
		t.Error("two planets explained where one is allowed")
	}
}
