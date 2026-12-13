package tw103d

import (
	"math"
	"strconv"
	"strings"
	"testing"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/internal/events/twtext"
)

// Big sales against 1.03d's 16-bit break-off edge (haggle_model.go),
// from a player's own prod sessions (December 2026).

// sellOffers feeds a capture to the session state and, at each first
// offer of a sale, asks the exact haggle for its bid; next is the bid
// the player typed then.
type sellOffer struct {
	seq         int64
	offer, next int64
	bid         int64
	broke       bool // the player's bid was broken off
}

func sellOffers(t *testing.T, name string) (*Actions, []sellOffer) {
	t.Helper()
	dec := &twtext.Decoder{}
	acts := newActions()
	turns := capture(t, name)
	var out []sellOffer
	for i, tr := range turns {
		evs := dec.Turn(tr)
		acts.Turn(tr, evs)
		for _, e := range evs {
			o, ok := e.(*events.Trade)
			if !ok || o.Step != events.TradeOffer || o.Side != "sell" || o.Counter != nil || i+1 >= len(turns) {
				continue
			}
			tk := &trade{st: acts.st, haggle: "exact", failed: map[string]string{}, tooMany: map[string]int{}}
			b := *o.Price
			if k := strings.TrimSuffix(tk.offer(o), "\r"); k != "" {
				b, _ = strconv.ParseInt(k, 10, 64)
			}
			next, _ := strconv.ParseInt(strings.TrimSuffix(turns[i+1].Keys, "\r"), 10, 64)
			so := sellOffer{seq: tr.Seq, offer: *o.Price, next: next, bid: b}
			// The next turn's events say how the player's bid went.
			for _, e := range dec.Turn(turns[i+1]) {
				if f, ok := e.(*events.Trade); ok && f.Step == events.TradeFailed {
					so.broke = true
				}
			}
			out = append(out, so)
		}
	}
	return acts, out
}

// The prod session's six 250-hold equipment sales (offers 30,202 to
// 32,876, alignment -1,740) that the old exact model broke off at its
// first bid, 9.9% over: any X the offers allow has its edge past
// 32,767, so a refused bid breaks off whatever it is. Exact now bids
// only what the least X takes, still over the offer.
func TestExactSellWrapProd(t *testing.T) {
	_, offers := sellOffers(t, "103d_sell_wrap.jsonl")
	if len(offers) != 6 {
		t.Fatalf("%d first offers of a sale, want 6", len(offers))
	}
	for _, o := range offers {
		// The least X: the offer over 1 + (m+r)/1000 at m -20, r 3.
		least := int64(math.Floor((float64(o.offer) - 0.5) / 0.983))
		if !o.broke || o.bid >= o.next || o.bid < o.offer || o.bid > least {
			t.Errorf("seq %d: offer %d, bid %d (the player's %d, broken off %v), want %d to %d",
				o.seq, o.offer, o.bid, o.next, o.broke, o.offer, least)
		}
	}
}

// One port (sector 668) in another prod session: sales of 95 and 96
// holds haggled at 10% over; 250 holds at 27,785 broke off at 30,563
// (past the wrap); 247 holds at 25,830 haggled at 28,413 (under it).
// The model, learning the port's m from the small sales, bids the 250
// under the bid that broke off, and keeps following the 247 haggle.
func TestExactSellWrapEdge(t *testing.T) {
	acts, offers := sellOffers(t, "103d_sell_wrap_247.jsonl")
	var big, edge *sellOffer
	for i := range offers {
		switch offers[i].offer {
		case 27785:
			big = &offers[i]
		case 25830:
			edge = &offers[i]
		}
	}
	if big == nil || edge == nil {
		t.Fatalf("offers %+v", offers)
	}
	if !big.broke || big.bid >= big.next || big.bid < big.offer {
		t.Errorf("250 holds: %+v, want a bid under the %d that broke off", *big, big.next)
	}
	if edge.broke || edge.bid < edge.offer {
		t.Errorf("247 holds: %+v", *edge)
	}
	r, ok := acts.st.hag.mRange[haggleKey{priceKey{668, "equipment"}, "sell"}]
	if !ok {
		t.Fatal("the 247-hold haggle dropped the model")
	}
	t.Logf("m %d..%d; 250 holds bid %d (broken off at %d); 247 holds bid %d", r[0], r[1], big.bid, big.next, edge.bid)
}

// A sale the port broke off (a third prod session: 250 holds at
// 32,016, the player's 35,217, "best"'s own 10% opening, broken off):
// the trade action docks again at once and takes the port's price,
// rather than fail. The capture has the player docking again too
// (Enter for the T and quantity defaults the action types), then
// bidding 33,471, where the action takes the 30,429 offered.
func TestTradeRedocksAfterBreakOff(t *testing.T) {
	dec := &twtext.Decoder{}
	acts := newActions()
	turns := capture(t, "103d_sell_breakoff.jsonl")
	i := 0
	for ; turns[i].Seq <= 142; i++ {
		acts.Turn(turns[i], dec.Turn(turns[i]))
	}
	act, err := acts.New("trade", []byte(`{"sell":{"equipment":"all"},"haggle":"good"}`))
	if err != nil {
		t.Fatal(err)
	}
	var typed []string
	s := act.Step(nil, nil)
	for ; s.Done == nil && i < len(turns); i++ {
		tr, prev := turns[i], turns[i-1]
		typed = append(typed, s.Keys)
		// Enter takes the prompt's default, which the action typed.
		same := s.Keys == tr.Keys ||
			tr.Keys == "\r" && strings.Contains(prev.Prompt.Line, "["+strings.ToUpper(strings.TrimSuffix(s.Keys, "\r"))+"]")
		if !same {
			break
		}
		evs := dec.Turn(tr)
		acts.Turn(tr, evs)
		s = act.Step(tr, evs)
	}
	if s.Done != nil || turns[i].Seq != 150 || s.Keys != "\r" {
		t.Fatalf("typed %q, stopped at seq %d wanting %q (done %+v); want the 30,429 offer at seq 150 taken",
			typed, turns[i].Seq, s.Keys, s.Done)
	}
}
