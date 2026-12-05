package world

import (
	"fmt"
	"slices"

	"github.com/mrdon/twvault/internal/events"
)

// Space lanes. The night's maintenance destroys every fighter and mine
// left on the major space lanes, and mails The Federation's warning
// (a lane_cleared notice). Probed in 1.03d (a fighter left in every
// sector of every course, and next to them): the lanes are exactly the
// sectors of the game's shortest courses, both ways, between the
// StarDock and each class 0 port (Sol included), and between the class
// 0 ports other than Sol; Sol's courses to the others are not lanes,
// and no sector off a course lost its fighter. Guards left there are
// lost and the ship sleeps unguarded, so a rival charts the lanes it
// can from what it knows (the course plotter, which costs no turns)
// and never parks in one; the Federation's mail adds any it missed.

// LaneRoutes are the courses that make the lanes, from the StarDock and
// the class 0 ports the rival knows: each from and to, in order.
func (w *World) LaneRoutes() [][2]int {
	dock := w.StarDock()
	if dock == 0 {
		return nil
	}
	var shops []int
	for _, id := range w.SectorIDs() {
		if p := w.Sectors[id].Port; p != nil && p.Class == 0 && id != dock {
			shops = append(shops, id)
		}
	}
	var out [][2]int
	for _, s := range shops {
		out = append(out, [2]int{dock, s}, [2]int{s, dock})
	}
	for i, a := range shops {
		for _, b := range shops[i+1:] {
			if a != 1 && b != 1 {
				out = append(out, [2]int{a, b}, [2]int{b, a})
			}
		}
	}
	return out
}

func routeKey(r [2]int) string { return fmt.Sprintf("%d-%d", r[0], r[1]) }

// NextLaneRoute is a lane course not yet plotted, ok false when every
// known one is.
func (w *World) NextLaneRoute() ([2]int, bool) {
	for _, r := range w.LaneRoutes() {
		if !w.Plotted[routeKey(r)] {
			return r, true
		}
	}
	return [2]int{}, false
}

// ChartLane records a lane course the plotter gave (path nil: none was
// found, so it is not asked again).
func (w *World) ChartLane(r [2]int, path []int) {
	if w.Plotted == nil {
		w.Plotted = map[string]bool{}
	}
	w.Plotted[routeKey(r)] = true
	for _, s := range path {
		w.addLane(s)
	}
}

func (w *World) addLane(s int) {
	if w.Lanes == nil {
		w.Lanes = map[int]bool{}
	}
	w.Lanes[s] = true
}

// Lane says whether a sector is on a major space lane, as far as the
// rival knows.
func (w *World) Lane(s int) bool { return w.Lanes[s] }

// LaneList is the known lane sectors, in order.
func (w *World) LaneList() []int {
	out := sortedKeys(w.Lanes)
	slices.Sort(out)
	return out
}

// laneNotice learns a lane from the Federation's mail.
func (w *World) laneNotice(n *events.Notice) {
	if n.Kind == "lane_cleared" && n.Sector != nil {
		w.addLane(*n.Sector)
		if w.ParkedAt == *n.Sector {
			w.LaneLost += deref(n.Count)
		}
	}
}

func deref(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}
