package tw103d

import (
	"math"
	"math/rand"
	"strconv"
	"strings"
	"testing"

	"github.com/mrdon/twvault/internal/events"
)

// simPort haggles as 1.03d's port trade procedure does (haggle_model.go
// has the rules, read from TW2002.OVR).
type simPort struct {
	rng *rand.Rand
	buy bool    // the player's side
	m   int     // the port's own number for the product
	x   float64 // the hidden price of the lot
	k   int     // bids allowed: k+1
}

// result of one haggle: the price (0 when the port broke off or gave
// up), the first offer, and the experience the game pays.
type simResult struct {
	price, first int64
	exp          int
}

// haggle plays one product's haggling against bid, which answers each
// offer event as the trade action does.
func (p *simPort) haggle(sector int, product string, bid func(*events.Trade) string) simResult {
	side := "sell"
	if p.buy {
		side = "buy"
	}
	var res simResult
	var counter *int64
	var o int64
	for n := 1; n <= p.k+1; {
		if counter == nil || !p.insult(*counter) {
			r := p.rng.Intn(7) - 3
			o = int64(math.Floor(p.x*(1+float64(p.m+r)/1000) + 0.5))
		}
		if res.first == 0 {
			res.first = o
		}
		ev := &events.Trade{Step: events.TradeOffer, Product: product, Side: side, Sector: &sector,
			Quantity: events.Ptr(40), Price: events.Ptr(o), Counter: counter, Final: n == p.k+1}
		keys := bid(ev)
		b := o
		if s := strings.TrimSuffix(keys, "\r"); s != "" {
			v, err := strconv.ParseInt(s, 10, 64)
			if err != nil {
				panic(keys)
			}
			b = v
		}
		counter = &b
		if p.insult(b) {
			continue // asked again, not counted
		}
		bf := float64(b)
		if p.buy && p.x <= bf || !p.buy && p.x >= bf {
			res.price = b
			pct := p.x / bf
			if !p.buy {
				pct = bf / p.x
			}
			switch int(pct * 100) {
			case 100:
				res.exp = 5
			case 99:
				res.exp = 2
			case 98:
				res.exp = 1
			}
			return res
		}
		// The edge as 1.03d keeps it, in a 16-bit Integer.
		t := float64(int16(int64(p.x*(1-float64(p.m)/(250*float64(n))) + 0.5)))
		if p.buy && t > bf || !p.buy && t < bf {
			return res // broke off
		}
		p.x = 0.7*p.x + 0.3*bf
		n++
	}
	return res // refused at the final offer
}

func (p *simPort) insult(b int64) bool {
	bf := float64(b)
	return p.x*1.5 < bf || p.x/1.5 > bf
}

// simTrade answers offers with the trade action's haggle mode, its
// session state following the offers as the event stream's would.
func simTrade(st *state, mode string) func(*events.Trade) string {
	var t *trade
	return func(e *events.Trade) string {
		if e.Counter == nil {
			t = &trade{st: st, haggle: mode, failed: map[string]string{}, tooMany: map[string]int{}}
		}
		st.hag.trade(e, 0, nil)
		return t.offer(e)
	}
}

// done tells the session state how the haggle ended.
func simDone(st *state, sector int, product string, buy bool, r simResult) {
	side := "sell"
	if buy {
		side = "buy"
	}
	e := &events.Trade{Step: events.TradeFailed, Product: product, Side: side, Sector: &sector}
	if r.price > 0 {
		e.Step, e.Price = events.TradeDone, events.Ptr(r.price)
	}
	st.hag.trade(e, 0, nil)
}

type simStats struct {
	n, failed, exp int
	gain           float64 // percent better than the first offer, summed
	worst          float64
}

func (s *simStats) add(buy bool, r simResult) {
	s.n++
	s.exp += r.exp
	if r.price == 0 {
		s.failed++
		return
	}
	g := float64(r.first-r.price) / float64(r.first) * 100
	if !buy {
		g = -g
	}
	if s.n == 1 || g < s.worst {
		s.worst = g
	}
	s.gain += g
}

// simulate runs haggles at ports of random m, price and patience;
// visits is how many haggles each port gets in a row.
func simulate(t *testing.T, mode string, buy bool, ports, visits int) simStats {
	return simulateLots(t, mode, buy, ports, visits, 300, 6300)
}

// simulateLots is simulate with lots priced xlo to xhi.
func simulateLots(t *testing.T, mode string, buy bool, ports, visits int, xlo, xhi float64) simStats {
	rng := rand.New(rand.NewSource(1))
	var s simStats
	products := []string{"fuel_ore", "organics", "equipment"}
	for i := 0; i < ports; i++ {
		st := &state{prices: map[priceKey]float64{}}
		product := products[i%3]
		lo, hi := mPrior(product, buy)
		m := lo + rng.Intn(hi-lo+1)
		x := xlo + rng.Float64()*(xhi-xlo)
		for v := 0; v < visits; v++ {
			p := &simPort{rng: rng, buy: buy, m: m, x: x * (0.9 + rng.Float64()*0.2), k: 1 + rng.Intn(6)}
			r := p.haggle(i, product, simTrade(st, mode))
			simDone(st, i, product, buy, r)
			s.add(buy, r)
		}
	}
	t.Logf("%s %v: %d haggles, %.2f%% better than the first offer (worst %.2f%%), %d broken off, %.2f exp each",
		mode, map[bool]string{true: "buy", false: "sell"}[buy], s.n, s.gain/float64(s.n-s.failed), s.worst, s.failed,
		float64(s.exp)/float64(s.n))
	return s
}

// Exact haggling, against ports that haggle by 1.03d's rules: it never
// loses a trade and beats best, more so once it has learnt the port.
func TestExactHaggleSim(t *testing.T) {
	for _, buy := range []bool{true, false} {
		best := simulate(t, "good", buy, 3000, 1)
		exact := simulate(t, "exact", buy, 3000, 1)
		learnt := simulate(t, "exact", buy, 600, 5)
		if exact.failed > 0 || learnt.failed > 0 {
			t.Errorf("buy %v: exact lost %d and %d trades", buy, exact.failed, learnt.failed)
		}
		bg := best.gain / float64(best.n-best.failed)
		eg := exact.gain / float64(exact.n)
		lg := learnt.gain / float64(learnt.n)
		if eg < bg+2 || lg < eg {
			t.Errorf("buy %v: exact %.2f%% (learnt %.2f%%), best %.2f%%", buy, eg, lg, bg)
		}
		if exact.exp < best.exp {
			t.Errorf("buy %v: exact earned %d experience, best %d", buy, exact.exp, best.exp)
		}
	}
}

// Lots past 1.03d's 16-bit break-off edge (a sale whose X*k reaches
// 32,768 breaks off at any bid it refuses): exact never loses one.
// Best, which bids blind to it, loses most big sales.
func TestExactHaggleBigLots(t *testing.T) {
	for _, buy := range []bool{true, false} {
		best := simulateLots(t, "good", buy, 1500, 1, 20000, 50000)
		exact := simulateLots(t, "exact", buy, 1500, 1, 20000, 50000)
		learnt := simulateLots(t, "exact", buy, 300, 5, 20000, 50000)
		if exact.failed > 0 || learnt.failed > 0 {
			t.Errorf("buy %v: exact lost %d and %d trades", buy, exact.failed, learnt.failed)
		}
		if !buy && best.failed < best.n/2 {
			t.Errorf("good lost %d of %d big sales; the sim misses the wrap", best.failed, best.n)
		}
		if g := exact.gain / float64(exact.n); g < 0 {
			t.Errorf("buy %v: exact %.2f%% worse than the first offer", buy, -g)
		}
	}
}

// Every mode on sales of 250-hold equipment lots (25,000 to 40,000, as
// in the prod sessions): only exact and none never break off, and
// exact gains more than auto, which breaks off whenever its 4% is past
// X.
func TestBigSaleModes(t *testing.T) {
	fails := map[string]int{}
	gain := map[string]float64{}
	for _, mode := range []string{"auto", "hard", "good", "exact", "none"} {
		s := simulateLots(t, mode, false, 1500, 1, 25000, 40000)
		fails[mode] = s.failed
		if s.n > s.failed {
			gain[mode] = s.gain / float64(s.n-s.failed)
		}
	}
	if fails["exact"] > 0 || fails["none"] > 0 {
		t.Errorf("broken off: %v", fails)
	}
	if fails["auto"] == 0 || gain["exact"] <= gain["none"] {
		t.Errorf("broken off %v, gains %v", fails, gain)
	}
}

// The model's bids for one known haggle: an equipment buy at a port of
// m 50, the lot's price 2,000, offers with r 0 and 4 bids allowed.
func TestExactHaggleBids(t *testing.T) {
	p := &simPort{rng: rand.New(rand.NewSource(3)), buy: true, m: 50, x: 2000, k: 3}
	st := &state{prices: map[priceKey]float64{}}
	var bids []string
	trade := simTrade(st, "exact")
	r := p.haggle(7, "equipment", func(e *events.Trade) string {
		k := trade(e)
		bids = append(bids, strings.TrimSuffix(k, "\r"))
		return k
	})
	simDone(st, 7, "equipment", true, r)
	t.Logf("bids %v, paid %d for a first offer of %d", bids, r.price, r.first)
	if r.price == 0 || len(bids) != 4 {
		t.Fatalf("bids %v: %+v", bids, r)
	}
	// Each refused bid is at the edge of breaking off for every m the
	// offers allow: the first, knowing only that equipment's m is 20 to
	// 65, at round(X*(1-20/250)) for the X that m 20 gives (2,100/1.017).
	// The last, at the final offer, is the most X can be by then.
	if first, _ := strconv.Atoi(bids[0]); first < 1895 || first > 1905 {
		t.Errorf("first bid %d, want about 1,900", first)
	}
	if r.price > 1930 {
		t.Errorf("paid %d, want well under the 2,000 the port started at", r.price)
	}
	// What it learnt of m narrows the next haggle there.
	learnt := st.hag.mRange[haggleKey{priceKey{7, "equipment"}, "buy"}]
	lo, hi := learnt[0], learnt[1]
	if lo > 50 || hi < 50 || hi-lo > 20 {
		t.Errorf("learnt m %d..%d, want 50 within", lo, hi)
	}
}

// The model gives up (and the action bids as best does) on haggling
// its rules can't explain, and forgets the port's m it learnt.
func TestExactHaggleUnexplained(t *testing.T) {
	st := &state{prices: map[priceKey]float64{}}
	sec := 3
	off := func(price int64, counter *int64) *events.Trade {
		return &events.Trade{Step: events.TradeOffer, Product: "organics", Side: "buy", Sector: &sec,
			Quantity: events.Ptr(40), Price: events.Ptr(price), Counter: counter}
	}
	st.hag.trade(off(2000, nil), 0, nil)
	if st.hag.model == nil {
		t.Fatal("no model at the first offer")
	}
	st.hag.mRange = map[haggleKey][2]int{st.hag.key: {40, 50}}
	// A counter far above the first offer after a bid under it: no X
	// and m explain it.
	st.hag.trade(off(2600, events.Ptr(int64(1800))), 0, nil)
	if st.hag.model != nil {
		t.Errorf("model kept: %+v", st.hag.model.cands)
	}
	if _, ok := st.hag.mRange[haggleKey{priceKey{3, "organics"}, "buy"}]; ok {
		t.Error("the learnt m was kept")
	}
	tr := &trade{st: st, haggle: "exact", failed: map[string]string{}, tooMany: map[string]int{}, offers: 1}
	if got := tr.offer(off(2600, events.Ptr(int64(1800)))); got != "\r" && !strings.HasSuffix(got, "\r") {
		t.Errorf("fallback typed %q", got)
	}
}
