package tw103d

import (
	"strings"
	"testing"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/internal/events/twtext"
)

// The haggle action picks up a trade where the player left it, replayed
// against the session the trade action played with "best"
// (twtext/testdata/103d_trade_best.jsonl): from the port's quantity
// question, its first offer, or after a counter (taken as the player's
// opening bid), it types what best typed then, and stops once that
// product is traded: a sale's ends at the next product's question.
func TestReplayHaggle(t *testing.T) {
	for _, c := range []struct {
		start int64
		side  string
		price int64
	}{
		{14, "buy", 1909},  // "How many holds of Equipment do you want to buy [40]?"
		{15, "buy", 1909},  // "We'll sell them for 2,028": the opening bid, 1,825
		{16, "buy", 1909},  // after the counter 1,825: 80% back, 1,859
		{22, "sell", 4720}, // a sale's quantity question; ends at the next product's question
		{26, "sell", 4720}, // the port's final offer, after the counter 4,838: 20% past it
	} {
		d := replay(t, "103d_trade_best.jsonl", c.start, "haggle", `{"haggle":"best"}`)
		if !d.OK || len(d.Trades) != 1 || d.Trades[0].Side != c.side || d.Trades[0].Price != c.price {
			t.Errorf("haggle from seq %d: %+v, want a %s at %d", c.start, d, c.side, c.price)
		}
	}
}

// Sessions captured for it (December 2026, a scratch universe): the
// player docked by hand, answered the quantity and countered, then the
// haggle action finished the trade.
func TestReplayHaggleByHand(t *testing.T) {
	for _, c := range []struct {
		file  string
		start int64
		args  string
		side  string
		qty   int
		price int64
	}{
		// "How many holds of Equipment do you want to sell [5]?": 5,
		// then 708 (10% over 644); final 653, 664 (20% past) taken.
		{"103d_haggle_quantity.jsonl", 54, `{"haggle":"best","quantity":5}`, "sell", 5, 664},
		// The player's 728 against 687 brought 689: 720 (80% back)
		// taken. The next product's question is left to the player.
		{"103d_haggle.jsonl", 13, `{"haggle":"best"}`, "sell", 20, 720},
		// A buy: the player's 255 against 272 brought 270; 258, then
		// 263 (60% back) taken.
		{"103d_haggle.jsonl", 16, `{"haggle":"best"}`, "buy", 10, 263},
	} {
		d := replay(t, c.file, c.start, "haggle", c.args)
		if !d.OK || len(d.Trades) != 1 || d.Trades[0].Side != c.side || d.Trades[0].Quantity != c.qty ||
			d.Trades[0].Price != c.price {
			t.Errorf("%s from seq %d: %+v, want a %s of %d at %d", c.file, c.start, d, c.side, c.qty, c.price)
		}
	}
}

// Only at a port's question: at the command prompt it does nothing.
func TestHaggleWrongPrompt(t *testing.T) {
	a := newActions()
	a.Turn(&events.Turn{Prompt: events.Prompt{Kind: events.PromptCommand}}, nil)
	act, err := a.New("haggle", []byte(`{"haggle":"best"}`))
	if err != nil {
		t.Fatal(err)
	}
	if s := act.Step(nil, nil); s.Done == nil || s.Done.Reason != events.ReasonWrongPrompt {
		t.Fatalf("haggle at the command prompt: %+v", s)
	}
	if _, err := a.New("haggle", []byte(`{"haggle":"hardest"}`)); err == nil {
		t.Fatal("a bad haggle mode was taken")
	}
}

// QA D3, from a session captured for it (December 2026): the player
// docked by hand and typed "4" at the quantity question (seq 8), then
// erased it (seq 9). With the answer part typed, haggle refuses rather
// than type after it ("4" then "50" is 450); erased, it answers.
func TestReplayHagglePartAnswer(t *testing.T) {
	for _, c := range []struct {
		start int64
		ok    bool
	}{{8, false}, {9, true}} {
		dec := &twtext.Decoder{}
		acts := newActions()
		for _, tr := range capture(t, "103d_haggle_typed.jsonl") {
			if tr.Seq <= c.start {
				acts.Turn(tr, dec.Turn(tr))
			}
		}
		act, err := acts.New("haggle", []byte(`{"haggle":"best"}`))
		if err != nil {
			t.Fatal(err)
		}
		s := act.Step(nil, nil)
		if c.ok != (s.Done == nil) {
			t.Fatalf("haggle from seq %d: %+v", c.start, s)
		}
		if !c.ok && (s.Done.Reason != events.ReasonWrongPrompt || !strings.Contains(s.Done.Error, "part typed (4)")) {
			t.Fatalf("haggle from seq %d: %+v", c.start, s.Done)
		}
	}
}

// QA D4, from sessions captured for it (December 2026): the player
// countered a sale by hand twice; the port called the second counter an
// insult ("So, you think I'm as stupid as you look? Make a real
// offer.") and offered again. Haggle goes on from there and sells.
// In the second, haggle's own bid draws "What do you take me for, a
// fool?  Make a real offer!", and it still sells.
func TestReplayHaggleInsult(t *testing.T) {
	for _, c := range []struct {
		file  string
		start int64
		price int64
	}{
		{"103d_haggle_insult.jsonl", 10, 3997},
		{"103d_haggle_insult_bid.jsonl", 10, 3902},
	} {
		d := replay(t, c.file, c.start, "haggle", `{"haggle":"best"}`)
		if !d.OK || len(d.Trades) != 1 || d.Trades[0].Side != "sell" || d.Trades[0].Price != c.price {
			t.Errorf("%s: %+v, want a sale at %d", c.file, d, c.price)
		}
	}
}

// QA D4 itself (103d_haggle_slow2.jsonl, captured with the fix): the
// player's counter typed with a pause in it (3,674 as "36", then "74"),
// the port's final offer, then haggle: it reports the sale, not a
// refusal. (103d_haggle_slow.jsonl is the same before the fix, where
// the pause settled a "sale" at 37 and haggle said it wasn't traded.)
func TestReplayHaggleAfterSlowCounter(t *testing.T) {
	d := replay(t, "103d_haggle_slow2.jsonl", 10, "haggle", `{"haggle":"best"}`)
	if !d.OK || len(d.Trades) != 1 || d.Trades[0].Price != 3425 || d.Trades[0].Quantity != 50 {
		t.Fatalf("%+v", d)
	}
}

// Exact from mid-trade (twtext/testdata/103d_trade_exact.jsonl): the
// session's haggle model followed the offers and counters before the
// action started, so it bids on as the trade action did.
func TestReplayHaggleExact(t *testing.T) {
	for _, start := range []int64{
		113, // "How many holds of Fuel Ore do you want to buy [40]?"
		114, // the first offer, 552: the opening bid, 448
		116, // after the counters 448 and 467: 469 next
	} {
		d := replay(t, "103d_trade_exact.jsonl", start, "haggle", `{"haggle":"exact"}`)
		if !d.OK || len(d.Trades) != 1 || d.Trades[0].Side != "buy" || d.Trades[0].Price != 482 {
			t.Errorf("haggle from seq %d: %+v, want a buy at 482", start, d)
		}
	}
}
