// Package probeplan plans ether probe launches: which sectors to send
// a handful of probes to so that, between them, they show as many of
// the sectors worth looking at as possible.
//
// A probe flies the game's own course and every sector on it gets a
// full display (1.03d TWO04.PAS LaunchProbe), so a plan is only as good
// as its prediction of the course. Courses therefore port the game's
// plotter exactly (COMMON.PAS PlotCourse) rather than any shortest
// path: where two routes are equally short the game picks one by its
// own scan order, and a different pick would show different sectors.
//
// The package is pure: it knows nothing of the helper or its notebook.
// The caller hands it the warps and what it knows of each sector.
package probeplan

import "slices"

// maxHops is the longest course the plotter finds: it gives up once its
// level counter reaches 300, the launch sector being level 1.
const maxHops = 299

// Graph is the universe's warps as the game's course plotter sees them.
type Graph struct {
	// Warps[s] is sector s's warps; Warps[0] is unused. Their order
	// doesn't matter: the plotter's pick depends only on the order it
	// visits sectors in (see Courses).
	Warps [][]int
	// Avoid says whether the plotter avoids a sector (nil: none). 1.03d
	// avoids a sector by blanking its warps in the plotter's table, so a
	// course may still end in one but never pass through it, and from
	// an avoided sector there is no course at all.
	Avoid func(s int) bool
	// Enter says whether a course may go into a sector at all, even to
	// end there (nil: any). The game has no such rule: it is for a
	// caller that keeps out of sectors of its own (the helper's
	// hazards) yet wants the game's pick among the courses left.
	Enter func(s int) bool
}

// Sectors is the highest sector number.
func (g Graph) Sectors() int { return len(g.Warps) - 1 }

func (g Graph) out(s int) []int {
	if s <= 0 || s >= len(g.Warps) || (g.Avoid != nil && g.Avoid(s)) {
		return nil
	}
	return g.Warps[s]
}

// Tree is the game's course from one sector to every other: they form
// a tree, since the plotter fixes each sector's previous one once.
type Tree struct {
	From   int
	Parent []int // the sector before each on its course; 0 off the tree
	Hops   []int // warps from From; -1 where no course reaches
}

// Courses is the course the game plots from a sector to every other.
//
// PlotCourse is a breadth-first search done level by level: for each
// level it scans sectors 1..1000 in order and, for each one at that
// level, marks its unmarked warps as the next level with it as their
// previous sector. So of the equally short ways into a sector the game
// takes the one through the lowest-numbered sector of the level before.
// (A queue-ordered search differs from the third level on: it visits a
// level in the order its sectors were found, not by number.) The plotter stops scanning once it marks the
// destination, but every sector on the way there was marked in an
// earlier, complete level, so one full search gives every course.
func Courses(g Graph, from int) Tree {
	n := g.Sectors()
	t := Tree{From: from, Parent: make([]int, n+1), Hops: make([]int, n+1)}
	for i := range t.Hops {
		t.Hops[i] = -1
	}
	if from <= 0 || from > n {
		return t
	}
	t.Hops[from] = 0
	level := []int{from}
	for hops := 1; len(level) > 0 && hops <= maxHops; hops++ {
		// Sectors are marked as the next level while this one is scanned
		// in number order; marking a slice of flags and collecting them
		// afterwards by number is the same scan without a 1..1000 loop
		// per level.
		var next []int
		for _, s := range level {
			for _, w := range g.out(s) {
				if w <= 0 || w > n || t.Hops[w] >= 0 || g.Enter != nil && !g.Enter(w) {
					continue
				}
				t.Hops[w], t.Parent[w] = hops, s
				next = append(next, w)
			}
		}
		slices.Sort(next)
		level = next
	}
	return t
}

// Path is the course to a sector, the launch sector first; nil when the
// game has none (or to the launch sector itself, where 1.03d refuses to
// launch).
func (t Tree) Path(to int) []int {
	if to <= 0 || to >= len(t.Hops) || t.Hops[to] <= 0 {
		return nil
	}
	p := make([]int, t.Hops[to]+1)
	for i, s := len(p)-1, to; i >= 0; i, s = i-1, t.Parent[s] {
		p[i] = s
	}
	return p
}
