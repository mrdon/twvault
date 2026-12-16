package assist

import (
	"encoding/json"
	"os"
	"slices"
	"testing"

	"github.com/mrdon/twvault/internal/events"
)

// The helper's routes are the game's courses wherever its own rules
// don't intervene: over the real 1.03d universe and courses in
// probeplan's capture, with the warp map known, its route is the
// course the game plotted, including the 48 the capture holds where an
// ordinary breadth-first search picks another, equally short, route.
// With sectors avoided the helper keeps out of them as hazards: it
// never ends a route in one, where the game's course may end, and
// routes even from one, where the game plots nothing.
func TestRoutesAreTheGamesCourses(t *testing.T) {
	b, err := os.ReadFile("probeplan/testdata/courses.json")
	if err != nil {
		t.Fatal(err)
	}
	var c struct {
		Warps [][]int `json:"warps"`
		Plots []struct {
			From, To    int
			Avoid, Path []int
		} `json:"plots"`
	}
	if err := json.Unmarshal(b, &c); err != nil {
		t.Fatal(err)
	}
	h := &helper{w: plainWorld()}
	h.w.SetMap(&events.WarpMap{Warps: c.Warps})
	same := 0
	for _, p := range c.Plots {
		h.w.Avoids = map[int]bool{}
		for _, s := range p.Avoid {
			h.w.Avoids[s] = true
		}
		got := h.route(p.From, p.To)
		switch {
		case h.w.Avoids[p.From]:
			continue // the game plots nothing from there; the helper's call
		case h.w.Avoids[p.To]:
			if got != nil {
				t.Errorf("%d -> %d: route %v ends in an avoided sector", p.From, p.To, got)
			}
			continue
		}
		if !slices.Equal(got, p.Path) {
			t.Errorf("%d -> %d (avoiding %v): route %v, the game plotted %v", p.From, p.To, p.Avoid, got, p.Path)
			continue
		}
		if p.Path != nil {
			if hops := h.hopsFrom(p.From)[p.To]; hops != len(p.Path)-1 {
				t.Errorf("%d -> %d: %d hops, the course has %d", p.From, p.To, hops, len(p.Path)-1)
			}
			if kp := h.knownPath(p.From, p.To); !slices.Equal(kp.Path, p.Path) && kp.Note == "" {
				t.Errorf("%d -> %d: TraderView path %v", p.From, p.To, kp.Path)
			}
		}
		same++
	}
	if same < 200 {
		t.Fatalf("only %d courses compared", same)
	}
	// Passing through suspects a script lets by keeps the game's pick.
	h.w.Avoids = nil
	for _, p := range c.Plots[:20] {
		if len(p.Avoid) == 0 && p.Path != nil {
			if got := h.routeThrough(p.From, p.To, func(int) bool { return true }); !slices.Equal(got, p.Path) {
				t.Errorf("%d -> %d through suspects: %v, the game plotted %v", p.From, p.To, got, p.Path)
			}
		}
	}
}
