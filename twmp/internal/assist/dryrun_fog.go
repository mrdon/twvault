package assist

import (
	"fmt"
	"slices"

	"github.com/canonical/starlark/starlark"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/world"
)

// Past the explored map (twmp/docs/bridge.md, "The dry run"): what lies
// beyond a sector never seen can't be known, but the preview should
// still show the plan's shape, so the dry run carries on with honest
// placeholders. The ship enters the unexplored sector; its warps out
// are unknown, so each further sector explored is a placeholder (a
// negative number, drawn as "?", never a real sector). A script that
// looks for a trading pair "finds" one after a few of them: the last
// two placeholders become its ports, and the trading plays out between
// them. Every beat past the map is marked Guess, the steps say
// "illustrative", and nothing real is invented: no sector numbers, no
// prices, no port names.

const (
	maxFog    = 12 // placeholder sectors a dry run makes before it folds
	findAfter = 4  // placeholders searched before a pair turns up
)

// dryFog is a dry run's place past the explored map.
type dryFog struct {
	lost  bool     // the ship is where its warps out are unknown
	trail []int    // the way in: the last known sector, then each sector since
	made  int      // placeholders made: the next is -(made+1)
	links [][2]int // the warps flown past the map, each a -> b
	pair  [2]int   // the illustrative pair's ports, once found (0: none)
}

func (f *dryFog) next() int { return -(f.made + 1) }

// used is whether the run went past the map.
func (f *dryFog) used() bool { return len(f.links) > 0 }

// neighbours is the sectors s was flown to or from past the map.
func (f *dryFog) neighbours(s int) []int {
	var out []int
	for _, l := range f.links {
		for i, x := range l {
			if x == s && !slices.Contains(out, l[1-i]) {
				out = append(out, l[1-i])
			}
		}
	}
	slices.Sort(out)
	return out
}

func (f *dryFog) inPair(s int) bool { return s != 0 && (f.pair[0] == s || f.pair[1] == s) }

// guessed is whether a warp from a to b is a guess: it leaves from
// where the warps are unknown, or goes to a placeholder.
func (d *dryRun) guessed(b int) bool { return d.fog.lost || b < 0 }

// arrived updates the fog after a warp from a to b.
func (d *dryRun) arrived(a, b int) {
	f := &d.fog
	if d.guessed(b) {
		if !slices.Contains(f.links, [2]int{a, b}) {
			f.links = append(f.links, [2]int{a, b})
		}
	}
	switch {
	case b < 0 || d.h.sectorView(b) == nil:
		if !f.lost {
			f.trail = []int{a}
		}
		if n := len(f.trail); n > 1 && f.trail[n-2] == b {
			f.trail = f.trail[:n-1] // back the way it came
		} else {
			f.trail = append(f.trail, b)
		}
		f.lost = true
	default:
		f.lost, f.trail = false, nil
	}
}

// fogStep explores one more sector past the map: a density scan where
// the ship carries a scanner (the real explore scans before entering
// sectors it hasn't scanned), then a warp into a new placeholder.
func (d *dryRun) fogStep() bool {
	f := &d.fog
	if f.made >= maxFog {
		d.capped = true
		d.stopHere(fmt.Sprintf("It explores on past %d unknown sectors.", maxFog))
		return false
	}
	if d.kind == SceneKindPlan && d.h.scanner() != "" {
		d.beats.add(Beat{T: beatScan, At: d.h.w.Here, Label: "density scan", Guess: true})
	}
	s := f.next()
	f.made++
	return d.warp(s)
}

// fogBack is one warp back the way the ship came in: the only course
// out of the unknown the dry run can honestly assume.
func (d *dryRun) fogBack() bool {
	t := d.fog.trail
	if len(t) < 2 {
		d.noCourse(d.h.w.Here)
		return false
	}
	d.unknown = append(d.unknown, "The way back out of unexplored space is assumed to be the way in.")
	return d.warp(t[len(t)-2])
}

// moveInFog is a move() past the map: into the next placeholder (what
// nearest_unexplored() offered), to a sector flown to or from, or back
// toward a known one the way the ship came in.
func (d *dryRun) moveInFog(to int) starlark.Value {
	c, f := d.h, &d.fog
	here := c.w.Here
	var ok bool
	switch {
	case to == f.next():
		ok = d.fogStep()
	case slices.Contains(f.neighbours(here), to):
		ok = d.warp(to)
	case to > 0 && f.lost:
		ok = d.fogBack()
	default:
		d.noCourse(to)
		return nil
	}
	if !ok {
		return nil
	}
	n := c.w.Here
	return d.done(&events.Done{Action: "move", OK: true, Sector: &n})
}

// foundPair is the illustrative pair a script's pairs() sees once the
// search has gone far enough past the map: the last two sectors
// explored, as ports of unknown trade. Its find is a beat of its own.
func (d *dryRun) foundPair() (world.Pair, bool) {
	f := &d.fog
	if f.pair[0] == 0 {
		t := f.trail
		if !f.lost || f.made < findAfter || len(t) < 2 || t[len(t)-1] >= 0 || t[len(t)-2] >= 0 {
			return world.Pair{}, false
		}
		f.pair = [2]int{t[len(t)-2], t[len(t)-1]}
		d.beats.add(Beat{T: beatFind, At: f.pair[1], Path: []int{f.pair[0], f.pair[1]},
			Label: "a trading pair (illustrative)", Guess: true})
		d.unknown = append(d.unknown, "Where it finds a pair, and what the ports pay.")
	}
	return world.Pair{Buy: f.pair[0], Sell: f.pair[1], Product: "equipment", Back: "organics"}, true
}

// fogPair is the illustrative pair when a and b are its ports.
func (d *dryRun) fogPair(a, b int) (world.Pair, bool) {
	f := &d.fog
	if f.pair[0] == 0 || !f.inPair(a) || !f.inPair(b) || a == b {
		return world.Pair{}, false
	}
	return world.Pair{Buy: f.pair[0], Sell: f.pair[1], Product: "equipment", Back: "organics"}, true
}

// fogDock is a trade at an illustrative port: the turns it takes, and
// no amounts, since nothing is known of the port.
func (d *dryRun) fogDock() (*events.Done, bool) {
	if !d.spend(cmpOr(d.h.nb.Cost["trade"], 1)) {
		return nil, false
	}
	d.beats.add(Beat{T: beatTrade, At: d.h.w.Here, Label: "trade (illustrative)", Guess: true})
	return &events.Done{Action: "trade", OK: true}, true
}

// pairsValue is the illustrative pair as pairs() lists one.
func pairsValue(p world.Pair) starlark.Value {
	return record(map[string]starlark.Value{"buy": starlark.MakeInt(p.Buy), "sell": starlark.MakeInt(p.Sell),
		"product": starlark.String(p.Product), "back": starlark.String(p.Back), "unsure": starlark.False,
		"hops": starlark.MakeInt(0), "low": starlark.String("")})
}

// fogSector is a placeholder as the scene draws it: fog, a guess, and
// a port of unknown trade if it is one of the pair's.
func (d *dryRun) fogSector(s int) SceneSector {
	out := SceneSector{S: s, Fog: true, Guess: true}
	if d.fog.inPair(s) {
		out.Port = "???"
	}
	return out
}

// dryPair is the illustrative pair, on a dry run's copy only.
func (h *helper) dryPair() (world.Pair, bool) {
	if h.dry == nil {
		return world.Pair{}, false
	}
	return h.dry.foundPair()
}
