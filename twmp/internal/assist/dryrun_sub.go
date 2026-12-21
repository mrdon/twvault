package assist

import "fmt"

// A script's library calls in a dry run: the helper's own errands
// (goto, explore, pair...), built as the real call builds them, then
// predicted a warp and a dock at a time. Each says how it ends, or
// false when the prediction stops inside it.

// maxDryLegs bounds the warps one library call predicts.
const maxDryLegs = 500

func (d *dryRun) library(sub errand) (end, bool) {
	switch x := sub.(type) {
	case *goTo:
		return d.goTo(x.to)
	case *explore:
		return d.explore(x.want)
	case *pairTrade:
		return d.pair(x)
	case *tradeHere:
		return d.tradeHere(x)
	case *probe:
		d.beats.add(Beat{T: beatAct, At: d.h.w.Here, Label: "send " + plural(x.want, "probe")})
		d.unknown = append(d.unknown, "What the probes show.")
		return done("Probes sent."), true
	}
	d.beats.add(Beat{T: beatRisk, At: d.h.w.Here, Why: sub.label() + ": can't be predicted"})
	d.stopHere(sub.label() + ": what it meets on the way.")
	return end{}, false
}

// goTo flies the game's course to a sector a warp at a time, refusing
// one through a sector the helper keeps out of (errand_move.go).
func (d *dryRun) goTo(to int) (end, bool) {
	c := d.h
	for range maxDryLegs {
		if c.w.Here == to {
			return done(fmt.Sprintf("Arrived at %d.", to)), true
		}
		if to < 0 || d.fog.lost {
			if d.moveInFog(to) == nil {
				return end{}, false
			}
			continue
		}
		path := d.course(to)
		if path == nil {
			d.noCourse(to)
			return end{}, false
		}
		if s := c.offCourse(path[1:], c.scanner() == "holo", nil); s != 0 {
			d.beats.add(Beat{T: beatAvoid, At: s, Why: c.keepsOut(s)})
			return fail(c.notGoing(to, s)).because(ReasonHazard), true
		}
		if !d.warp(path[1]) {
			return end{}, false
		}
	}
	d.stopHere(fmt.Sprintf("The way to %d.", to))
	return end{}, false
}

// explore visits n sectors not yet seen, nearest first; past the
// explored map each is a placeholder (dryrun_fog.go).
func (d *dryRun) explore(n int) (end, bool) {
	got := 0
	for got < n {
		if d.fog.lost {
			if !d.fogStep() {
				return end{}, false
			}
			got++
			continue
		}
		path := d.h.unexplored()
		if path == nil {
			return fail(fmt.Sprintf("Nothing unexplored in reach. Explored %s.", num(got))), true
		}
		for _, s := range path {
			if !d.warp(s) {
				return end{}, false
			}
		}
		got++
	}
	return done("Explored " + plural(got, "sector") + "."), true
}

// pair trades a pair round after round: a dock at each end and the
// warp between, until the rounds are done, a port runs low (its
// predicted stock under the "Stop at" %), or the turns run short.
func (d *dryRun) pair(x *pairTrade) (end, bool) {
	c, p := d.h, x.p
	if here := c.w.Here; here != p.Buy && here != p.Sell {
		if en, ok := d.goTo(p.Buy); !ok || en.kind == NoteFailed {
			return en, ok
		}
	}
	for r := 0; r < x.rounds; r++ {
		if why := c.pairLow(p, x.stopAt); why != "" {
			return done(fmt.Sprintf("Pair trading: %s done, %s.", plural(r, "round"), why)).because(ReasonLow), true
		}
		for range 2 {
			at := c.w.Here
			sell, buy := p.Back, p.Product
			if at == p.Sell {
				sell, buy = p.Product, p.Back
			}
			if !d.dockFor(sell, buy) || !d.warp(p.Buy+p.Sell-at) {
				return end{}, false
			}
		}
	}
	return done(fmt.Sprintf("Pair trading: %s.", plural(x.rounds, "round"))), true
}

// dockFor trades at the port here: sells a product, buys another ("":
// none).
func (d *dryRun) dockFor(sell, buy string) bool {
	s, b := map[string]any{}, map[string]any{}
	if sell != "" {
		s[sell] = "all"
	}
	if buy != "" {
		b[buy] = "max"
	}
	dn, ok := d.dock(s, b)
	if ok && !dn.OK {
		d.beats.add(Beat{T: beatRisk, At: d.h.w.Here, Why: "no port to trade at"})
		d.stopHere(fmt.Sprintf("Trading at %d.", d.h.w.Here))
		return false
	}
	return ok
}

// tradeHere sells what the port here buys and buys a load; Trade to
// then sails it to the pair's other port and sells it there.
func (d *dryRun) tradeHere(x *tradeHere) (end, bool) {
	all := map[string]any{}
	for _, prod := range []string{"fuel_ore", "organics", "equipment"} {
		all[prod] = "all"
	}
	buy := map[string]any{}
	if x.buy != "" && x.buy != nothing {
		buy[x.buy] = "max"
	}
	if dn, ok := d.dock(all, buy); !ok {
		return end{}, false
	} else if !dn.OK {
		return fail("Stopped: " + words(dn) + "."), true
	}
	if x.then == 0 {
		return done("Traded."), true
	}
	if en, ok := d.goTo(x.then); !ok || en.kind == NoteFailed {
		return en, ok
	}
	if dn, ok := d.dock(all, map[string]any{}); !ok {
		return end{}, false
	} else if !dn.OK {
		return fail("Stopped: " + words(dn) + "."), true
	}
	return done(fmt.Sprintf("Traded here and at %d.", x.then)), true
}
