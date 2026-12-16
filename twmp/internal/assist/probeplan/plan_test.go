package probeplan

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

// covered is the weight a set of destinations shows, by LaunchProbe's
// rules (Shows): the plain definition the planner must reach.
func covered(t Tree, o Sight, targets []int) float64 {
	seen := map[int]bool{}
	var v float64
	for _, to := range targets {
		for _, s := range o.Shows(t.Path(to)) {
			if !seen[s] {
				seen[s] = true
				v += o.weight(s)
			}
		}
	}
	return v
}

// bestBrute tries every set of up to k destinations no probe dies on
// the way to.
func bestBrute(t Tree, o Sight, k int) float64 {
	var cands []int
	for s := 1; s < len(t.Hops); s++ {
		if t.Hops[s] > 0 && !o.Dies(t.Path(s)) {
			cands = append(cands, s)
		}
	}
	best := 0.0
	var pick func(i int, chosen []int)
	pick = func(i int, chosen []int) {
		best = max(best, covered(t, o, chosen))
		if len(chosen) == k {
			return
		}
		for j := i; j < len(cands); j++ {
			pick(j+1, append(chosen, cands[j]))
		}
	}
	pick(0, nil)
	return best
}

// randomUniverse is a small universe of n sectors, warps mostly both
// ways, some one-way, a few dead ends.
func randomUniverse(r *rand.Rand, n int) Graph {
	warps := make([][]int, n+1)
	add := func(a, b int) {
		if a != b && !slices.Contains(warps[a], b) && len(warps[a]) < 6 {
			warps[a] = append(warps[a], b)
		}
	}
	for s := 2; s <= n; s++ { // a spanning tree keeps most of it reachable
		p := 1 + r.IntN(s-1)
		add(p, s)
		if r.IntN(5) > 0 {
			add(s, p)
		}
	}
	for range r.IntN(n) {
		a, b := 1+r.IntN(n), 1+r.IntN(n)
		add(a, b)
		if r.IntN(3) > 0 {
			add(b, a)
		}
	}
	return Graph{Warps: warps}
}

func TestPlanIsOptimal(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for trial := range 400 {
		n := 5 + r.IntN(8)
		g := randomUniverse(r, n)
		w := make([]float64, n+1)
		stops, own := map[int]bool{}, map[int]bool{}
		for s := 1; s <= n; s++ {
			w[s] = float64(r.IntN(4)) // zeros: FedSpace, skipped sectors
			switch r.IntN(8) {
			case 0:
				stops[s] = true
			case 1, 2:
				own[s] = true
			}
		}
		if trial%3 == 0 {
			g.Avoid = func(s int) bool { return s == n }
		}
		o := Sight{Weight: func(s int) float64 { return w[s] },
			Stops: func(s int) bool { return stops[s] }, Fighters: func(s int) bool { return own[s] }}
		from := 1 + r.IntN(n)
		tr := Courses(g, from)
		for k := 1; k <= 3; k++ {
			p := Make(g, from, k, o)
			want := bestBrute(tr, o, k)
			var dests []int
			for _, x := range p.Targets {
				dests = append(dests, x.Sector)
			}
			got := covered(tr, o, dests)
			for _, x := range p.Targets {
				if o.Dies(x.Path) {
					t.Fatalf("trial %d: a probe to %d dies", trial, x.Sector)
				}
			}
			if math.Abs(got-want) > 1e-9 || math.Abs(p.Value-got) > 1e-9 || len(p.Targets) > k {
				t.Fatalf("trial %d k=%d from %d: plan %v shows %v (says %v), best %v\nwarps %v w %v stops %v own %v",
					trial, k, from, dests, got, p.Value, want, g.Warps, w, stops, own)
			}
		}
	}
}

func TestPlanTargets(t *testing.T) {
	// 1 -> 2 -> 3 -> 4 and 1 -> 5 -> 6; 2 also -> 7.
	g := Graph{Warps: [][]int{nil, {2, 5}, {3, 7}, {4}, {}, {6}, {}, {}}}
	one := func(s int) float64 { return 1 }
	p := Make(g, 1, 2, Sight{Weight: one})
	if len(p.Targets) != 2 || p.Targets[0].Sector != 4 || p.Targets[1].Sector != 6 || p.Value != 5 || p.Sectors != 5 {
		t.Fatalf("plan: %+v", p)
	}
	if x := p.Targets[0]; !slices.Equal(x.Path, []int{1, 2, 3, 4}) || !slices.Equal(x.New, []int{2, 3, 4}) || x.Gain != 3 {
		t.Errorf("first: %+v", x)
	}

	// Own fighters in 3 hide 4 when it's the destination: the display
	// ends at 3 either way, so the plan picks 7's branch next instead.
	own := Sight{Weight: one, Fighters: func(s int) bool { return s == 3 }}
	p = Make(g, 1, 3, own)
	if p.Value != 5 || p.Sectors != 5 {
		t.Fatalf("own fighters: %+v", p)
	}
	for _, x := range p.Targets {
		if slices.Contains(x.Shows, 4) {
			t.Errorf("4 can't be shown: %+v", x)
		}
	}

	// Others' fighters in 2 destroy the probe: nothing through 2 is
	// worth sending one, and no plan sends one there.
	hostile := Sight{Weight: one, Stops: func(s int) bool { return s == 2 }}
	p = Make(g, 1, 3, hostile)
	if len(p.Targets) != 1 || p.Targets[0].Sector != 6 {
		t.Fatalf("hostile: %+v", p)
	}

	// Nothing worth seeing: no probes.
	if p := Make(g, 1, 3, Sight{Weight: func(int) float64 { return 0 }}); len(p.Targets) != 0 {
		t.Errorf("weightless: %+v", p)
	}
}

// A zero-weight tail isn't worth flying a probe further into: the
// destination is the last sector that counts.
func TestPlanStopsWhereWeightEnds(t *testing.T) {
	g := Graph{Warps: [][]int{nil, {2}, {3}, {4}, {}}}
	p := Make(g, 1, 1, Sight{Weight: func(s int) float64 { return map[int]float64{2: 1}[s] }})
	if len(p.Targets) != 1 || p.Targets[0].Sector != 2 {
		t.Fatalf("%+v", p)
	}
}

func TestRank(t *testing.T) {
	g := Graph{Warps: [][]int{nil, {2}, {1, 3, 4, 5}, {2}, {2}, {2}}}
	got := Rank(g, []int{1, 2}, 1, Sight{})
	if got[0].Sector != 1 || got[0].Value != 2 || got[1].Value != 1 {
		t.Errorf("%+v", got)
	}
}

func TestRealUniverse(t *testing.T) {
	c := loadCaptured(t)
	g := graphOf(c.Warps, nil)
	fed := func(s int) float64 {
		if s <= 10 {
			return 0
		}
		return 1
	}
	prev := 0.0
	for k := 1; k <= 25; k++ {
		p := Make(g, 1, k, Sight{Weight: fed})
		if p.Value < prev {
			t.Fatalf("%d probes show less than %d", k, k-1)
		}
		prev = p.Value
	}
	t.Logf("25 probes from sector 1 show %v sectors", prev)
}
