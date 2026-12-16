package probeplan

import (
	"cmp"
	"slices"
)

// Sight is what the caller knows of the sectors, for a probe.
type Sight struct {
	// Weight is what seeing a sector is worth; 0 or less: nothing (the
	// planner treats it as 0, which its optimality needs).
	Weight func(s int) float64
	// Stops says a probe is destroyed entering a sector: someone else's
	// fighters are there (1.03d: any number, any mode, not the player's
	// or their corporation's). Nothing past it is shown, and the
	// fighters' owner is told whose probe it was.
	Stops func(s int) bool
	// Fighters says a sector holds fighters a probe passes: the
	// player's own or their corporation's. 1.03d then doesn't show the
	// probe's destination if it is the next sector (LaunchProbe checks
	// the sector it just showed for any fighters, whoever's, before the
	// last one). nil: none known.
	Fighters func(s int) bool
}

func (o Sight) weight(s int) float64 {
	if o.Weight == nil {
		return 1
	}
	return max(o.Weight(s), 0)
}

func (o Sight) stops(s int) bool    { return o.Stops != nil && o.Stops(s) }
func (o Sight) fighters(s int) bool { return o.Fighters != nil && o.Fighters(s) }

// Shows is the sectors a probe sent along a course (launch sector
// first) is expected to show, in order, as 1.03d's LaunchProbe does: it
// shows each sector it enters until it enters one where it is
// destroyed, and the destination only if the sector before it has no
// fighters (or the destination is next door).
func (o Sight) Shows(path []int) []int {
	var out []int
	for i := 1; i < len(path); i++ {
		s := path[i]
		if o.stops(s) {
			break
		}
		if i == len(path)-1 && i > 1 && o.fighters(path[i-1]) {
			break
		}
		out = append(out, s)
	}
	return out
}

// Dies says a probe sent along a course is destroyed on the way: it
// enters a sector where it Stops. The planner never sends one so: the
// fighters' owner would learn whose probe it was. One whose destination
// isn't shown (own fighters just before it) never enters it.
func (o Sight) Dies(path []int) bool {
	for i := 1; i < len(path); i++ {
		if i == len(path)-1 && i > 1 && o.fighters(path[i-1]) {
			return false
		}
		if o.stops(path[i]) {
			return true
		}
	}
	return false
}

// Target is one probe of a plan.
type Target struct {
	Sector int   // where to send it
	Path   []int // the game's course there, the launch sector first
	Shows  []int // the sectors it is expected to show
	New    []int // those no earlier probe of the plan shows, worth something
	Gain   float64
}

// Plan is where to send probes from one sector.
type Plan struct {
	From    int
	Targets []Target
	Value   float64 // the weight of every sector the probes show
	Sectors int     // how many sectors worth something they show
}

// Make plans up to n probes from a sector: the destinations whose
// courses, between them, show the most weight.
//
// The courses from one sector form a tree (Courses), and what a probe
// shows is the part of its course from the launch sector down (Shows).
// Picking n such root paths to cover the most weight is solved exactly
// by long-path decomposition: split the tree into chains, each sector
// continuing into its heaviest subtree, and take the n heaviest chains.
// A chain hanging off another weighs no more than the part of the other
// below where it hangs, so each pick is the best still open.
//
// Two of LaunchProbe's ways decide which sectors can end a probe's
// display: one with fighters a probe dies in shows nothing (nor
// anything past it), and the sector after one with the player's own
// fighters shows only on its way somewhere else. A display can still
// end in a sector with the player's fighters by sending the probe one
// further (the destination isn't shown, and is never entered, so even
// a guarded one costs nothing).
//
// Fewer than n targets when fewer are worth sending.
func Make(g Graph, from, n int, o Sight) Plan {
	t := Courses(g, from)
	p := Plan{From: from}
	ch := chains(t, o)
	for _, c := range ch[:min(n, len(ch))] {
		p.add(t, c.target, o)
	}
	return p
}

// add appends a probe to the plan, crediting only what it shows new.
func (p *Plan) add(t Tree, to int, o Sight) {
	seen := map[int]bool{}
	for _, x := range p.Targets {
		for _, s := range x.Shows {
			seen[s] = true
		}
	}
	x := Target{Sector: to, Path: t.Path(to)}
	x.Shows = o.Shows(x.Path)
	for _, s := range x.Shows {
		if w := o.weight(s); !seen[s] && w > 0 {
			x.New = append(x.New, s)
			x.Gain += w
		}
	}
	p.Targets = append(p.Targets, x)
	p.Value += x.Gain
	p.Sectors += len(x.New)
}

type chain struct {
	value  float64
	end    int // the chain's last sector shown
	target int // where to send a probe to show down to end
}

// chains is the tree's long-path decomposition, heaviest first, only
// chains worth something.
func chains(t Tree, o Sight) []chain {
	n := len(t.Hops) - 1
	kids := make([][]int, n+1)
	var order []int // sectors by hops, so children come after parents
	for s := 1; s <= n; s++ {
		if t.Hops[s] > 0 {
			order = append(order, s)
			kids[t.Parent[s]] = append(kids[t.Parent[s]], s)
		}
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(t.Hops[a], t.Hops[b]) })

	// end[s] is where to send a probe so that its display ends at s,
	// 0 when none can. dead: a probe dies at or before s.
	end := make([]int, n+1)
	dead := make([]bool, n+1)
	for _, s := range order {
		if dead[t.Parent[s]] || o.stops(s) {
			dead[s] = true
			continue
		}
		switch {
		case t.Hops[s] == 1 || !o.fighters(t.Parent[s]):
			end[s] = s
		case o.fighters(s) && len(kids[s]) > 0:
			end[s] = kids[s][0]
		}
	}

	// best[s] is the most a display through s can add below its parent;
	// ok[s] says some display passes through s at all. heavy[s] is the
	// child a chain through s continues into, 0 to end it at s.
	best := make([]float64, n+1)
	ok := make([]bool, n+1)
	heavy := make([]int, n+1)
	for i := len(order) - 1; i >= 0; i-- {
		s := order[i]
		if dead[s] {
			continue
		}
		ok[s] = end[s] != 0
		var top float64
		for _, c := range kids[s] {
			// Ties go to the first child (lowest number): a chain that
			// gains nothing more by going deeper ends where it is, so a
			// probe isn't sent further than it needs.
			if ok[c] && (heavy[s] == 0 || best[c] > top) {
				heavy[s], top = c, best[c]
			}
		}
		if heavy[s] != 0 {
			if end[s] != 0 && top <= 0 {
				heavy[s] = 0
				top = 0
			}
			ok[s] = true
		}
		best[s] = o.weight(s) + top
	}

	var out []chain
	for _, s := range order {
		// A chain starts at each sector its parent's chain doesn't
		// continue into (the launch sector's children all do).
		if !ok[s] || heavy[t.Parent[s]] == s || best[s] <= 0 {
			continue
		}
		e := s
		for heavy[e] != 0 {
			e = heavy[e]
		}
		out = append(out, chain{value: best[s], end: e, target: end[e]})
	}
	slices.SortStableFunc(out, func(a, b chain) int {
		return cmp.Or(cmp.Compare(b.value, a.value), cmp.Compare(t.Hops[a.end], t.Hops[b.end]), cmp.Compare(a.end, b.end))
	})
	return out
}
