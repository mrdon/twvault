package tw103d

import (
	"math"

	"github.com/mrdon/twvault/internal/events"
)

// 1.03d's haggling, read from the port trade procedure in TW2002.OVR
// and checked against 1,129 haggles in scratch universes (December
// 2026; none disagreed). A port holds, for the product being traded, a
// hidden price for the whole lot, X (the quantity times its unit
// price), and a number of its own, m, fixed per port and product:
// positive where it sells (fuel ore 40 to 90, organics 30 to 75,
// equipment 20 to 65, as Elder Prophet's "Perfect Haggle" for 2002 v3
// calls its MCIC), negative where it buys.
//
//   - Each offer is round(X * (1 + (m+r)/1000)), r a new random -3..3.
//   - It takes a bid at or above X on a buy, at or below it on a sale.
//   - It refuses any other bid n (counting from 1), and breaks off
//     ("TOOLOW"/"TOOHI") when the bid is past round(X*(1 - m/(250n))).
//     Otherwise X moves 30% of the way to the bid.
//   - That edge is kept in a 16-bit Integer (Trunc(X*k + 0.5) stored
//     to ds:0x3d76, compared sign-extended to the bid), so from 32,768
//     it wraps negative: a sale then breaks off at any bid it does not
//     take, and a buy never breaks off. Equipment lots of 250 holds
//     pass it (found in a prod session, December 2026: six sales broken
//     off at a first bid 9.9% over offers of 30,000 to 33,000, where
//     102 and 247 holds had haggled at the same 9.9%).
//   - It allows K+1 bids, K random 1 to 6, and calls its offer before
//     the last one final; refusing that one ends the haggling.
//   - A bid beyond X/1.5 or 1.5X (or a buy above the credits) is an
//     insult: asked again, and not counted. A bid the player's way of
//     their last only angers the port ("What do you take me for, a
//     fool?"): it counts like any other.
//
// So the haggle is solvable, as Perfect Haggle solves 2002's: keep every
// (m, X) the offers so far allow, bid each refused round at the edge of
// breaking off for all of them (each such bid drags X the most it can),
// and at the final offer bid the least X can be. Ports keep m, so what a
// haggle learns of it narrows the next one at that port.

// span is the half-open range [lo, hi) of X.
type span struct{ lo, hi float64 }

// mCand is a value of m the haggling allows, with the X it allows.
type mCand struct {
	m  int
	xs []span
}

// haggleModel follows one product's haggling at a port.
type haggleModel struct {
	buy   bool
	n     int // the bid the port waits for, from 1
	cands []mCand
}

// mPrior is the range of m a product's port has, before any haggling
// there: Perfect Haggle's ranges, which the measured ports kept to.
func mPrior(product string, buy bool) (lo, hi int) {
	switch product {
	case "fuel_ore":
		lo, hi = 40, 90
	case "organics":
		lo, hi = 30, 75
	default:
		lo, hi = 20, 65
	}
	if !buy {
		lo, hi = -hi, -lo
	}
	return lo, hi
}

// newHaggleModel starts at the port's first offer, with m in lo..hi.
func newHaggleModel(buy bool, lo, hi int, offer int64) *haggleModel {
	h := &haggleModel{buy: buy, n: 1}
	for m := lo; m <= hi; m++ {
		if xs := offerSpans(offer, m); len(xs) > 0 {
			h.cands = append(h.cands, mCand{m, xs})
		}
	}
	return h
}

// eps widens what the offers allow of X, for the game's Real48
// arithmetic against float64.
const eps = 1e-7

// offerSpans is the X an offer allows for m, over the random r.
func offerSpans(offer int64, m int) []span {
	var xs []span
	for r := -3; r <= 3; r++ {
		f := 1 + float64(m+r)/1000
		lo, hi := (float64(offer)-0.5)/f, (float64(offer)+0.5)/f
		xs = append(xs, span{lo * (1 - eps), hi * (1 + eps)})
	}
	return merge(xs)
}

// merge sorts spans and joins the ones that touch.
func merge(xs []span) []span {
	var out []span
	for _, s := range sortSpans(xs) {
		if s.lo >= s.hi {
			continue
		}
		if n := len(out); n > 0 && s.lo <= out[n-1].hi {
			out[n-1].hi = max(out[n-1].hi, s.hi)
			continue
		}
		out = append(out, s)
	}
	return out
}

func sortSpans(xs []span) []span {
	out := append([]span(nil), xs...)
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j].lo < out[j-1].lo; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

// clip keeps the part of xs within [lo, hi).
func clip(xs []span, lo, hi float64) []span {
	var out []span
	for _, s := range xs {
		if s := (span{max(s.lo, lo), min(s.hi, hi)}); s.lo < s.hi {
			out = append(out, s)
		}
	}
	return out
}

// both keeps what a and b both allow.
func both(a, b []span) []span {
	var out []span
	for _, s := range a {
		out = append(out, clip(b, s.lo, s.hi)...)
	}
	return merge(out)
}

// keep applies f to every candidate, dropping those left with no X.
func (h *haggleModel) keep(f func(c mCand) []span) {
	out := h.cands[:0]
	for _, c := range h.cands {
		if c.xs = f(c); len(c.xs) > 0 {
			out = append(out, c)
		}
	}
	h.cands = out
}

// k is the break-off factor of bid n for m.
func k(m, n int) float64 { return 1 - float64(m)/(250*float64(n)) }

// wrapAt is the least X whose break-off edge for bid n overflows the
// game's 16-bit Integer: X*k + 0.5 reaches 32,768. (Past 65,536 it
// wraps again, positive, but still never breaks off a buy nor spares a
// sale for lots under about 190,000 credits.)
func wrapAt(m, n int) float64 { return 32767.5 / k(m, n) }

// insult says whether bid b is outside X/1.5..1.5X for every X the
// model allows (true) or inside for every one (false); ok is false when
// it can't tell.
func (h *haggleModel) insult(b int64) (insult, ok bool) {
	in, out := false, false
	for _, c := range h.cands {
		for _, s := range c.xs {
			lo, hi := float64(b)/1.5, float64(b)*1.5
			if s.lo < hi && s.hi > lo {
				in = true
			}
			if s.lo < lo || s.hi > hi {
				out = true
			}
		}
	}
	return out && !in, !(in && out)
}

// refused takes a bid the port countered: it neither took it nor broke
// off, so X was past it and within the break-off edge; X then moved
// 30% of the way to it.
func (h *haggleModel) refused(b int64) {
	bf, n := float64(b), h.n
	h.keep(func(c mCand) []span {
		kk, t := k(c.m, n), wrapAt(c.m, n)
		xs := clip(c.xs, bf/1.5, bf*1.5)
		if h.buy {
			// Past t the edge wrapped: no bid breaks off a buy.
			xs = merge(append(clip(xs, bf, min((bf+0.5)/kk, t*(1+eps))),
				clip(xs, max(bf, t*(1-eps)), math.Inf(1))...))
		} else {
			// Past t any refused bid breaks off a sale.
			xs = clip(xs, (bf-0.5)/kk, min(bf, t*(1+eps)))
		}
		for i := range xs {
			xs[i] = span{0.7*xs[i].lo + 0.3*bf, 0.7*xs[i].hi + 0.3*bf}
		}
		return xs
	})
	h.n++
}

// offered takes the port's next offer.
func (h *haggleModel) offered(offer int64) {
	h.keep(func(c mCand) []span { return both(c.xs, offerSpans(offer, c.m)) })
}

// took takes a bid the port accepted.
func (h *haggleModel) took(b int64) {
	bf := float64(b)
	h.keep(func(c mCand) []span {
		if h.buy {
			return clip(c.xs, math.Inf(-1), bf+0.5)
		}
		return clip(c.xs, bf-0.5, math.Inf(1))
	})
}

// mRange is the m the haggling still allows.
func (h *haggleModel) mRange() (lo, hi int, ok bool) {
	if len(h.cands) == 0 {
		return 0, 0, false
	}
	return h.cands[0].m, h.cands[len(h.cands)-1].m, true
}

// bid is what to answer the port's offer with; ok is false when the
// model allows nothing (not 1.03d's haggling, or not seen from the
// start). The offer itself means taking it.
func (h *haggleModel) bid(offer int64, final bool) (b int64, ok bool) {
	if len(h.cands) == 0 {
		return 0, false
	}
	// The X the port could hold, and a buy's break-off edge for this bid
	// (of the most X: past its wrap no X breaks a buy off, so the edge
	// overstates it, which only bids safe).
	lo, hi := math.Inf(1), math.Inf(-1)
	edgeHi := math.Inf(-1)
	for _, c := range h.cands {
		lo, hi = min(lo, c.xs[0].lo), max(hi, c.xs[len(c.xs)-1].hi)
		edgeHi = max(edgeHi, c.xs[len(c.xs)-1].hi*k(c.m, h.n))
	}
	if h.buy {
		sure := int64(math.Ceil(hi)) // taken whatever X is
		if final {
			b = sure
		} else {
			// The least bid no X breaks off at: round(X*k) <= b.
			b = int64(math.Floor(edgeHi-0.5)) + 1
			b = max(b, int64(math.Ceil(hi/1.5))) // no insult
			b = min(b, sure)
		}
		return min(b, offer), true
	}
	sure := int64(math.Floor(lo))
	if final {
		b = sure
	} else {
		b = min(h.sellEdge(), int64(math.Floor(lo*1.5)))
		b = max(b, sure)
	}
	return max(b, offer), true
}

// sellEdge is the most a sale can bid with no X breaking off: the
// edge of the least X, or, for an X whose edge wrapped (so any refused
// bid breaks off), that X itself, where the port takes the bid.
func (h *haggleModel) sellEdge() int64 {
	b := int64(math.MaxInt64)
	for _, c := range h.cands {
		kk, t := k(c.m, h.n), wrapAt(c.m, h.n)*(1-eps)
		for _, s := range c.xs {
			if s.lo < t {
				b = min(b, int64(math.Ceil(s.lo*kk+0.5))-1)
			}
			if s.hi > t {
				b = min(b, int64(math.Floor(max(s.lo, t))))
			}
		}
	}
	return b
}

// haggleKey names the haggle a model follows.
type haggleKey struct {
	priceKey
	side string
}

// tracker follows the haggling the session shows, the player's own
// typing included, so a haggle action started mid-way knows what came
// before, and remembers each port's m for its next haggle.
type tracker struct {
	key   haggleKey
	model *haggleModel
	// mRange: per port, product and side, the m its haggles allowed.
	mRange map[haggleKey][2]int
}

// trade takes a trade event. credits are the player's, if known.
func (tk *tracker) trade(e *events.Trade, sector int, credits *int64) {
	if e.Sector != nil {
		sector = *e.Sector
	}
	key := haggleKey{priceKey{sector, e.Product}, e.Side}
	h := tk.model
	if h != nil && tk.key != key {
		h = nil
	}
	switch e.Step {
	case events.TradeOffer:
		if e.Price == nil {
			tk.model = nil
			return
		}
		if e.Counter == nil {
			tk.start(key, e.Side == "buy", *e.Price)
			return
		}
		if h == nil {
			return
		}
		b := *e.Counter
		insult, sure := h.insult(b)
		switch {
		case !sure:
			tk.drop()
		case insult || (h.buy && credits != nil && b > *credits):
			// Asked again, not counted.
		default:
			h.refused(b)
			h.offered(*e.Price)
			if len(h.cands) == 0 {
				tk.drop()
			}
		}
	case events.TradeDone:
		if h != nil && e.Price != nil {
			h.took(*e.Price)
			tk.learn()
		}
		tk.model = nil
	default:
		if h != nil {
			tk.learn() // what the bids before showed still holds
		}
		tk.model = nil
	}
}

// start follows a new haggle, from what the port's earlier haggles
// showed of m.
func (tk *tracker) start(key haggleKey, buy bool, offer int64) {
	lo, hi := mPrior(key.product, buy)
	if r, ok := tk.mRange[key]; ok {
		lo, hi = r[0], r[1]
	}
	tk.key, tk.model = key, newHaggleModel(buy, lo, hi, offer)
	if len(tk.model.cands) == 0 {
		tk.drop()
	}
}

// learn keeps what the haggle showed of the port's m.
func (tk *tracker) learn() {
	if lo, hi, ok := tk.model.mRange(); ok {
		if tk.mRange == nil {
			tk.mRange = map[haggleKey][2]int{}
		}
		tk.mRange[tk.key] = [2]int{lo, hi}
	} else {
		tk.drop()
	}
}

// drop gives up on the haggle (not as modelled) and on what was learnt
// of the port's m, which may be why.
func (tk *tracker) drop() {
	if tk.model != nil {
		delete(tk.mRange, tk.key)
	}
	tk.model = nil
}
