package probeplan

import (
	"encoding/json"
	"os"
	"slices"
	"testing"
)

// courses.json is real 1.03d output: a fresh universe's warp_map, then
// 290 courses its computer plotted (the plot action), 190 of them with
// six sectors avoided, some from an avoided sector.
type captured struct {
	Warps [][]int `json:"warps"`
	Plots []struct {
		From  int   `json:"from"`
		To    int   `json:"to"`
		Avoid []int `json:"avoid"`
		Path  []int `json:"path"` // null: no route
	} `json:"plots"`
}

func loadCaptured(t *testing.T) captured {
	t.Helper()
	b, err := os.ReadFile("testdata/courses.json")
	if err != nil {
		t.Fatal(err)
	}
	var c captured
	if err := json.Unmarshal(b, &c); err != nil {
		t.Fatal(err)
	}
	return c
}

func graphOf(warps [][]int, avoid []int) Graph {
	return Graph{Warps: append([][]int{nil}, warps...), Avoid: func(s int) bool { return slices.Contains(avoid, s) }}
}

func TestCoursesMatchTheGame(t *testing.T) {
	c := loadCaptured(t)
	var noRoute, avoided int
	for _, p := range c.Plots {
		got := Courses(graphOf(c.Warps, p.Avoid), p.From).Path(p.To)
		if !slices.Equal(got, p.Path) {
			t.Errorf("%d -> %d (avoiding %v): got %v, the game plotted %v", p.From, p.To, p.Avoid, got, p.Path)
		}
		if p.Path == nil {
			noRoute++
		}
		if len(p.Avoid) > 0 {
			avoided++
		}
	}
	if len(c.Plots) < 250 || noRoute == 0 || avoided == 0 {
		t.Fatalf("capture too thin: %d plots, %d without a route, %d with avoids", len(c.Plots), noRoute, avoided)
	}
}

// The game's pick among equally short courses isn't a queue-ordered
// search's: the capture must hold courses that tell them apart, or the
// test above proves nothing about the port's scan order.
func TestCapturedTiesNeedTheGamesOrder(t *testing.T) {
	c := loadCaptured(t)
	differ := 0
	for _, p := range c.Plots {
		if p.Path != nil && !slices.Equal(queueBFS(graphOf(c.Warps, p.Avoid), p.From, p.To), p.Path) {
			differ++
		}
	}
	if differ == 0 {
		t.Fatal("no captured course tells the game's order from a queue's")
	}
	t.Logf("%d of %d courses differ from a queue-ordered search", differ, len(c.Plots))
}

// queueBFS is an ordinary breadth-first search, as the helper's own
// routes are: warps tried lowest first, sectors visited in the order
// found.
func queueBFS(g Graph, from, to int) []int {
	prev := map[int]int{from: 0}
	q := []int{from}
	for len(q) > 0 {
		s := q[0]
		q = q[1:]
		for _, w := range slices.Sorted(slices.Values(g.out(s))) {
			if _, ok := prev[w]; !ok {
				prev[w] = s
				q = append(q, w)
			}
		}
	}
	if _, ok := prev[to]; !ok || to == from {
		return nil
	}
	var p []int
	for s := to; s != 0; s = prev[s] {
		p = append([]int{s}, p...)
	}
	return p
}

func TestCourseEdges(t *testing.T) {
	g := Graph{Warps: [][]int{nil, {2}, {3}, {1}}}
	tr := Courses(g, 1)
	if tr.Path(1) != nil || tr.Path(0) != nil || tr.Path(9) != nil {
		t.Error("no course to itself or outside the universe")
	}
	if got := tr.Path(3); !slices.Equal(got, []int{1, 2, 3}) {
		t.Errorf("one-way loop: %v", got)
	}
	// An avoided sector ends a course but is never passed through.
	g.Avoid = func(s int) bool { return s == 2 }
	tr = Courses(g, 1)
	if !slices.Equal(tr.Path(2), []int{1, 2}) || tr.Path(3) != nil {
		t.Errorf("avoiding 2: %v, %v", tr.Path(2), tr.Path(3))
	}
	if Courses(g, 2).Path(3) != nil {
		t.Error("from an avoided sector the game plots nothing")
	}
	// A sector the caller won't enter is neither passed nor reached.
	g.Avoid, g.Enter = nil, func(s int) bool { return s != 2 }
	tr = Courses(g, 1)
	if tr.Path(2) != nil || tr.Path(3) != nil || tr.Hops[2] != -1 {
		t.Errorf("not entering 2: %v, %v", tr.Path(2), tr.Path(3))
	}
}
