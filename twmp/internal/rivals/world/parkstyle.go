package world

// ParkStyle is the kind of hiding place a rival leans toward tonight.
// No one style is best: a bubble has one way in to guard but is where
// a hunter who knows the map looks first; a corridor (two entrances of
// one sector each) is less obvious and still has two choke points; a
// plain quiet sector off the lanes is least predictable. Each rival
// draws one a night by its persona (goals.parkStyle), so none is
// predictable.
type ParkStyle string

const (
	OffLane  ParkStyle = ""         // any quiet sector off the lanes
	InBubble ParkStyle = "bubble"   // inside a believed bubble
	Corridor ParkStyle = "corridor" // a two-entrance sector
)

// styleBonus is what a sector's fit to the style takes off its cost in
// ParkSpot: a believed bubble counts by its confidence, and its
// deepest sectors (farthest from the entrance) a little more.
func (w *World) styleBonus(style ParkStyle, s int) int {
	switch style {
	case InBubble:
		if b, ok := w.BubbleOf(s); ok && b.Confidence >= 5 {
			return 3 + b.Confidence/2 + min(2, w.depth(b, s))
		}
	case Corridor:
		if w.IsCorridor(s) && !w.Backdoor[s] {
			return 6
		}
	}
	return 0
}

// depth is how many warps s lies inside its bubble from the entrance.
func (w *World) depth(b Bubble, s int) int {
	w.Bubbles()
	dist := map[int]int{b.Entrance: 0}
	queue := []int{b.Entrance}
	for len(queue) > 0 {
		x := queue[0]
		queue = queue[1:]
		if x == s {
			return dist[x]
		}
		for _, n := range w.adj[x] {
			if _, ok := dist[n]; !ok && (n == s || inList(b.Sectors, n)) {
				dist[n] = dist[x] + 1
				queue = append(queue, n)
			}
		}
	}
	return 0
}

func inList(l []int, v int) bool {
	for _, x := range l {
		if x == v {
			return true
		}
	}
	return false
}
