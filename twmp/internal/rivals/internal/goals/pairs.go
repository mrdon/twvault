package goals

import (
	"context"
	"slices"

	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/knobs"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
)

// A rival picks the pair expected to pay most per turn, counting the
// trip there. A pair's round trip (two moves, two docks) is worth the
// units it can move times their margin, and both shrink as the ports
// drain: units to what the ports have left, margin to how full they
// are (world/market.go). So a rival leaves a pair it has drained for
// fresher ones, and pairs another rival has drained rank low, which
// spreads rivals over the map instead of crowding one pair.
//
// Tolls (world/tolls.go) are costs like any other: a round trip pays
// the toll at each port the rival has seen others' toll fighters at,
// and the way there the tolls on its cheapest course, each as the
// persona weighs it (agent.Persona.TollWeight). So a pair inside
// another's realm is worth less, and a rival moves to pairs outside it
// when they pay better net.

// A rival that lost knobs.K.ShakenDeaths ships within ShakenDays days
// (world.Shaken) trades only the safest pair: the nearest it knows,
// reached over sectors it plans no danger through, worked until it
// drains, with no exploring and no hop to a better pair across the
// map. Every move into a sector it hasn't seen lately is a roll against
// fighters and mines it can't afford (round 3: five of a merchant's
// seven deaths were on the way to a new pair or a shop).

// tripTurns is a round trip's turns: two moves and two docks.
const tripTurns = 4

// maxTrips is the most round trips counted toward a pair's worth: a
// day's turns are spent long before a fresh pair runs dry.
const maxTrips = 8

// option is a pair and what it is expected to pay.
type option struct {
	world.Pair
	trip  int // credits a round trip is expected to make now
	rate  int // credits per turn, counting the trip there
	moves int // moves from here to its first port
}

// lot is one product of a leg's load: units to carry and the credits
// each is expected to make.
type lot struct {
	Product       string
	Units, Margin int
	Afford        int // of Units, what the credits cover
}

// leg is the load to carry from one port to the next: every product
// the first sells and the next buys, best margin first, until room
// holds are full. A pair's product is only its best: once that runs
// low the holds fill with the others (a veteran's mixed load), so a
// pair whose equipment is drained still pays in organics or fuel ore
// rather than being left. units counts the holds the goods fill;
// worth counts only what the credits aboard can buy.
func leg(w *world.World, from, to, room int, credits int64) (lots []lot, units, worth, afford int) {
	floor := knobs.K.PortFloor
	for _, prod := range world.Products {
		if !w.Sells(from, prod) || !w.Buys(to, prod) {
			continue
		}
		a, b := w.Stock(from, prod), w.Stock(to, prod)
		if n, m := min(a.Above(floor), b.Above(floor)), world.Margin(prod, a.Percent, b.Percent); n > 0 && m > 0 {
			lots = append(lots, lot{Product: prod, Units: n, Margin: m})
		}
	}
	slices.SortStableFunc(lots, func(x, y lot) int { return y.Margin - x.Margin })
	out := lots[:0]
	for _, l := range lots {
		if room <= 0 {
			break
		}
		l.Units = min(l.Units, room)
		room -= l.Units
		units += l.Units
		cost := int64(world.UnitCost(l.Product, w.Stock(from, l.Product).Percent))
		n := int(min(int64(l.Units), max(0, credits)/cost))
		credits -= int64(n) * cost
		worth += n * l.Margin
		afford += n
		l.Afford = n
		out = append(out, l)
	}
	return out, units, worth, afford
}

// trip is what one round trip on the pair is expected to make, and the
// units each way. The credits aboard cap the outward load's worth, not
// its units: a rival short of credits draws on the bank, it doesn't
// give up on a pair.
func trip(w *world.World, p world.Pair) (credits, units, back int) {
	holds := w.Holds()
	_, units, credits, _ = leg(w, p.Buy, p.Sell, holds, w.Credits())
	_, back, c, _ := leg(w, p.Sell, p.Buy, holds, 1<<40)
	return credits + c, units, back
}

// pairTolls is the tolls a round trip on the pair pays, as the rival
// weighs them: one at each port its others' toll fighters hold.
func pairTolls(r *agent.Rival, p world.Pair) int {
	return (r.W.Toll(p.Buy) + r.W.Toll(p.Sell)) * r.TollWeight() / 100
}

// options ranks the usable pairs, best first; a pair whose outward
// load would be under least units, for want of goods or of credits, is
// left out.
func options(r *agent.Rival, least int) []option {
	w := r.W
	weight := r.TollWeight()
	routes := w.Routes(w.Here, r.TurnWorth(), weight)
	holds := max(1, w.Holds())
	var out []option
	for _, p := range usable(w) {
		route, ok := routes[p.Buy]
		if !ok {
			continue
		}
		d := route.Moves
		credits, units, _ := trip(w, p)
		if credits <= (w.Toll(p.Buy)+w.Toll(p.Sell))*r.P.TollWeight()/100 {
			continue // its tolls eat the margin
		}
		credits -= pairTolls(r, p) // in a big realm, maybe below 0: last resort
		_, _, _, afford := leg(w, p.Buy, p.Sell, holds, w.Credits())
		if units < least || afford+w.Cargo(p.Product) < min(least, fair(w)) {
			continue
		}
		_, all, _, _ := leg(w, p.Buy, p.Sell, 1<<30, 1<<40)
		n := max(1, min(maxTrips, all/holds))
		there := route.Tolls * weight / 100
		out = append(out, option{Pair: p, trip: credits, rate: (credits*n - there) / (d + tripTurns*n), moves: d})
	}
	slices.SortStableFunc(out, func(x, y option) int { return y.rate - x.rate })
	if w.Shaken() {
		// The safest first: the fewest moves away, then the best paying.
		slices.SortStableFunc(out, func(x, y option) int { return x.moves - y.moves })
	}
	return out
}

// mapKnown times the pairs wanted, known, is a map known well enough
// that, when most of its ports are worked by others too (contestedFrom
// percent, world.Contested), low pay means drained ports, not too few:
// ports found further on are drained as well. Seasons with three
// merchants found a pair or two in 20-30 steps of looking, every step
// a move the known pairs would have paid for; alone, looking finds
// full ports and pays.
const (
	mapKnown      = 8
	contestedFrom = 50
)

// fair is the fewest units a dock should trade to be worth it: a third
// of the holds, or any at all for a rival too poor to fill that many
// with the cheapest goods, which can only grow its money a load at a
// time.
func fair(w *world.World) int {
	third := w.Holds() / 3
	if w.Credits() < int64(third*world.UnitCost("fuel_ore", 100)) {
		return 1
	}
	return third
}

// least is the fewest units a load should be: a third of the holds,
// or in scraps mode a tenth. Scraps mode is for a rival that has
// explored all it can reach and finds every pair drained near the
// floor (seen with 6 rivals sharing a universe): small loads still pay,
// where the rival would otherwise end its day with turns unused.
func (g *Trade) least(w *world.World) int {
	if g.scraps {
		return max(1, w.Holds()/10)
	}
	return w.Holds() / 3
}

// choose picks the pair that pays best per turn, first asking the
// computer for fresh reports on the ports of the best few (it costs no
// turns): another rival may have drained them since the rival saw them.
// Among pairs paying within pickWithin percent of the best it picks by
// seed, so rivals with the same map need not pick alike. With
// mayExplore, it declines when even the best pays under exploreBelow
// credits a hold a turn, so the rival looks for fresh ports instead (up
// to exploreMoves steps a day). All three lean on the persona
// (persona.go).
func (g *Trade) choose(ctx context.Context, r *agent.Rival, mayExplore bool) bool {
	w := r.W
	for asked := 0; ; {
		opts := options(r, g.least(w))
		if len(opts) == 0 {
			return false
		}
		stale := 0
		for _, o := range opts[:min(len(opts), 3)] {
			for _, s := range []int{o.Buy, o.Sell} {
				if !w.ReportedToday(s) && !g.asked[s] {
					stale = s
					break
				}
			}
			if stale != 0 {
				break
			}
		}
		if stale != 0 && asked < knobs.K.ReportsPerChoice {
			asked++
			g.ask(ctx, r, stale)
			continue
		}
		if w.Shaken() {
			g.start(r, opts[0]) // the safest: no exploring, no pick by seed
			return true
		}
		if mayExplore && g.explored < exploreMoves(r) && opts[0].rate < exploreBelow(r)*max(1, w.Holds()) &&
			(len(usable(w)) < mapKnown*pairsWanted(r) || w.Contested() < contestedFrom) {
			r.Logf("trade: best pair pays %d/turn: exploring", opts[0].rate)
			return false
		}
		near := 1
		for near < len(opts) && opts[near].rate*100 >= opts[0].rate*(100-pickWithin(r)) {
			near++
		}
		o := opts[r.Rand.IntN(near)]
		g.start(r, o)
		return true
	}
}

// ask has the computer report on a port, once a day.
func (g *Trade) ask(ctx context.Context, r *agent.Rival, s int) {
	if g.asked == nil {
		g.asked = map[int]bool{}
	}
	g.asked[s] = true
	if _, err := r.Do(ctx, "port_report", map[string]any{"sector": s}); err != nil {
		r.Logf("trade: port report %d: %v", s, err)
	}
}

func (g *Trade) start(r *agent.Rival, o option) {
	p := o.Pair
	g.pair, g.target, g.tries, g.probes = &p, p.Buy, 0, 0
	r.W.LastPair = &p
	r.W.TurnWorth = o.rate // what a move is worth now: a detour's cost
	g.unload = stuck(r.W, p)
	r.Logf("trade: pair %d -> %d (%s, back %q), trip %d, %d/turn; %d pairs known, %d explored, %d%% contested, %d%% tolled", p.Buy, p.Sell, p.Product, p.Back,
		o.trip, o.rate, len(usable(r.W)), g.explored, r.W.Contested(), r.W.TollShare())
}

// better says whether another pair pays clearly more per turn than one
// more round trip on this one, counting the trip there.
func (g *Trade) better(r *agent.Rival) bool {
	if r.W.Shaken() {
		return false // kept until it drains
	}
	credits, _, _ := trip(r.W, *g.pair)
	here := (credits - pairTolls(r, *g.pair)) / tripTurns
	for _, o := range options(r, g.least(r.W)) {
		if o.Pair != *g.pair {
			return o.rate*100 > here*(100+knobs.K.SwitchGain)
		}
	}
	return false
}

// stuck is a port to sell cargo at before working the pair: cargo
// neither of its ports buys takes holds the pair needs. 0 if none.
func stuck(w *world.World, p world.Pair) int {
	holds := w.Holds()
	dist := w.Dist()
	for _, prod := range world.Products {
		n := w.Cargo(prod)
		if n == 0 || n < holds/5 || w.Buys(p.Buy, prod) || w.Buys(p.Sell, prod) {
			continue
		}
		best, bestD := 0, 0
		for _, s := range w.SectorIDs() {
			d, ok := dist[s]
			if !ok || !w.Buys(s, prod) || w.Stock(s, prod).Amount < n/2 || w.Busted[s] {
				continue
			}
			if best == 0 || d < bestD {
				best, bestD = s, d
			}
		}
		if best != 0 {
			return best
		}
	}
	return 0
}
