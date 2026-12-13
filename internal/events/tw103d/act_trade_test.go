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

	// Taking the price would be refused, and offering the credits can
	// get insults forever: offer 0, also after a counter, which ends
	// the haggling.
	for _, counter := range []*int64{nil, events.Ptr(int64(300))} {
		offer.Counter = counter
		if got := tr.offer(offer); got != "0\r" {
			t.Errorf("counter %v: sent %q, want 0\\r", counter, got)
		}
	}

	// Next dock: ask for what the credits buy at that price, with room
	// for it to move: 300*0.9/73.8 is 3.
	q := &events.Trade{Step: events.TradeQuantity, Product: "equipment", Side: "buy", Sector: sector,
		Default: events.Ptr(5)}
	if got := tr.quantity(q); got != "3\r" {
		t.Errorf("quantity: sent %q, want 3\\r", got)
	}

	// Fewer than the lot that cost too much, even with credits to
	// cover it: a smaller lot can cost more per unit.
	a.st.credits = events.Ptr(int64(5000))
	if got := tr.quantity(q); got != "4\r" {
		t.Errorf("quantity after a lot too dear: sent %q, want 4\\r", got)
	}

	// With credits enough, the game's suggestion stands.
	delete(tr.tooMany, "equipment")
	if got := tr.quantity(q); got != "5\r" {
		t.Errorf("quantity with credits: sent %q, want 5\\r", got)
	}

	// The dock ends without the buy: it docks again for it, up to
	// maxRetries times.
	if s := tr.end(); s.Keys != "p" || s.Done != nil {
		t.Errorf("end after a buy the credits did not cover: %+v", s)
	}
	tr.retries = maxRetries
	tr.asked["equipment"] = true
	tr.failed["equipment"] = events.ReasonCredits
	if s := tr.end(); s.Done == nil || s.Done.Reason != events.ReasonCredits {
		t.Errorf("end after the last dock: %+v", s)
	}
}

// Best's opening bid on one Equipment, from TestActions103d sessions:
// 72 and 73 truncated to 64 and 65 (11% under) and the port broke off
// each time; rounded up they stay within 10%. A big lot's bid is as
// truncated (103d_trade_best.jsonl: 1,825 against 2,028).
func TestTradeBestSmallLot(t *testing.T) {
	for _, c := range []struct {
		price   int64
		qty     int
		credits int64
		want    string
	}{{72, 1, 110, "65\r"}, {73, 1, 110, "66\r"}, {2028, 40, 100000, "1825\r"}} {
		a := newActions()
		a.st.credits = events.Ptr(c.credits)
		act, err := a.New("trade", []byte(`{"buy":{"equipment":"max"},"haggle":"best"}`))
		if err != nil {
			t.Fatal(err)
		}
		got := act.(*trade).offer(&events.Trade{Step: events.TradeOffer, Product: "equipment", Side: "buy",
			Sector: events.Ptr(863), Quantity: events.Ptr(c.qty), Price: events.Ptr(c.price)})
		if got != c.want {
			t.Errorf("opening at %d: %q, want %q", c.price, got, c.want)
		}
	}
}

// Hard haggling against offers a 1.03d port made in a real session
// (twtext/testdata/103d_trades.want): opens 7% the player's way, closes
// a third of the gap while the port counters, takes a final offer.
func TestTradeHardHaggle(t *testing.T) {
	a := newActions()
	a.st.credits = events.Ptr(int64(100000))
	act, err := a.New("trade", []byte(`{"buy":{"organics":"max"},"sell":{"equipment":"all"},"haggle":"hard"}`))
	if err != nil {
		t.Fatal(err)
	}
	tr := act.(*trade)
	sector := events.Ptr(67)
	offer := func(side string, price int64, counter *int64, final bool) string {
		return tr.offer(&events.Trade{Step: events.TradeOffer, Product: "organics", Side: side, Sector: sector,
			Quantity: events.Ptr(18), Price: events.Ptr(price), Counter: counter, Final: final})
	}
	// Burtson sold 18 organics: 631, then 625 to an offer of 560 (it took 575).
	if got := offer("buy", 631, nil, false); got != "586\r" {
		t.Errorf("opening buy: %q", got)
	}
	if got := offer("buy", 625, events.Ptr(int64(586)), false); got != "599\r" {
		t.Errorf("after a counter: %q", got)
	}
	// Jimgrim bought them: 1329, final at 1348 to an offer of 1430.
	tr.offers = 0
	if got := offer("sell", 1329, nil, false); got != "1422\r" {
		t.Errorf("opening sale: %q", got)
	}
	if got := offer("sell", 1348, events.Ptr(int64(1430)), true); got != "\r" {
		t.Errorf("final offer: %q", got)
	}
}

// Best haggling, replayed against a session the trade action played
// with it in a scratch universe (twtext/testdata/103d_trade_best.jsonl,
// December 2026): every key it types must be the key typed then.
func TestReplayTradeBest(t *testing.T) {
	const buy, sell = `{"buy":{"equipment":"max"},"haggle":"best"}`, `{"sell":{"equipment":"all"},"haggle":"best"}`
	for _, c := range []struct {
		start int64
		args  string
		side  string
		price int64
		first int64 // the port's first price
	}{
		// 2,028 to an opening of 1,825; 1,982 to 1,859 (80% back);
		// 1,909 (60% back) taken, for 1 experience.
		{12, buy, "buy", 1909, 2028},
		// Final offer of 4,691 to 4,838: 20% past it, 4,720, taken.
		{20, sell, "sell", 4720, 4556},
		// Final at once: 2,016 to 1,890; 1,991 taken.
		{30, buy, "buy", 1991, 2062},
		{38, sell, "sell", 4731, 4531},
		{48, buy, "buy", 2026, 2095},
		{55, sell, "sell", 4663, 4502},
	} {
		d := replay(t, "103d_trade_best.jsonl", c.start, "trade", c.args)
		if !d.OK || len(d.Trades) != 1 || d.Trades[0].Side != c.side || d.Trades[0].Price != c.price {
			t.Errorf("trade from seq %d: %+v, want a %s at %d", c.start, d, c.side, c.price)
		}
		// Better than the first price by at least the 2% the
		// measurements found as its worst.
		if gain := (c.price - c.first) * 100 / c.first; c.side == "buy" && gain > -2 || c.side == "sell" && gain < 2 {
			t.Errorf("trade from seq %d: %d against a first price of %d", c.start, c.price, c.first)
		}
	}
}

// Exact haggling, replayed against a session the trade action played
// with it in a scratch universe (twtext/testdata/103d_trade_exact.jsonl,
// December 2026): every key it types must be the key typed then. The
// second visits to sectors 6, 644 and 904 bid from the m the first
// visits there learnt: the replay feeds the session from its start.
func TestReplayTradeExact(t *testing.T) {
	buy := func(p string) string { return `{"buy":{"` + p + `":"max"},"haggle":"exact"}` }
	sell := func(p string) string { return `{"sell":{"` + p + `":"all"},"haggle":"exact"}` }
	for _, c := range []struct {
		start int64
		args  string
		side  string
		price int64
		first int64 // the port's first price
	}{
		// 552, bids 448 467 469 468, final 501: 482 taken (2 exp).
		{111, buy("fuel_ore"), "buy", 482, 552},
		{123, sell("fuel_ore"), "sell", 1799, 1640},
		{133, buy("fuel_ore"), "buy", 174, 215},
		{146, sell("fuel_ore"), "sell", 1765, 1508},
		// Sector 6 again: the first bid 132, 37% under 210.
		{160, buy("fuel_ore"), "buy", 163, 210},
		{171, sell("fuel_ore"), "sell", 1943, 1584},
		{185, buy("fuel_ore"), "buy", 513, 598},
		{199, sell("fuel_ore"), "sell", 1673, 1502},
	} {
		d := replay(t, "103d_trade_exact.jsonl", c.start, "trade", c.args)
		if !d.OK || len(d.Trades) != 1 || d.Trades[0].Side != c.side || d.Trades[0].Price != c.price {
			t.Errorf("trade from seq %d: %+v, want a %s at %d", c.start, d, c.side, c.price)
			continue
		}
		// At least 9% better than the first price: twice what best
		// gets on average.
		if gain := (c.price - c.first) * 100 / c.first; c.side == "buy" && gain > -9 || c.side == "sell" && gain < 9 {
			t.Errorf("trade from seq %d: %d against a first price of %d", c.start, c.price, c.first)
		}
	}
}
