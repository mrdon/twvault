package world

import (
	"container/heap"
	"encoding/json"
	"slices"

	"github.com/mrdon/twvault/internal/events"
)

// Toll fighters, measured in 1.03d (December 2026, an emulator probe
// with the sector record edited to hold another player's toll
// fighters):
//
//   - they stop a ship until it pays TollPerFighter credits a fighter
//     (50 fighters: 250), for no turns; an autopilot course stops
//     there, paid or not;
//   - the toll doesn't reach the owner: it piles up in the sector (a
//     Real48 in the sector record, after the fighters' mode), and the
//     owner's `deployed` listing shows each sector's pile ("Tolls");
//     the owner gets mail for each (toll_received);
//   - the owner collects the pile into its credits aboard when it next
//     drops or takes fighters in the sector ("These fighters have
//     collected 500 credits toll! You transfer the credits to your
//     ship."), whatever the count, the same count included, for no
//     turns. Passing through collects nothing.
//
// So a trader weighs a toll as it would any cost: around it when a
// short detour exists, into the pay of a pair whose ports are tolled
// (goals/pairs.go); and a warlord collects (goals/collect.go). Both go
// only by fighters the rival was shown: a sector display or scan
// (Guards), the toll it was asked, its own listing.

// TollPerFighter is the credits a toll fighter asks a ship to pass.
const TollPerFighter = 5

// Toll is the credits the rival expects to pay to enter sector s:
// others' toll fighters it saw there, 0 for none.
func (w *World) Toll(s int) int {
	if g, ok := w.Guards[s]; ok && g.Mode == "toll" {
		return g.Count * TollPerFighter
	}
	return 0
}

// Route is a way to a sector: its moves and the tolls on it.
type Route struct{ Moves, Tolls int }

// Routes is the cheapest way from sector from to every sector reachable
// over known warps, keeping out of unsafe ones (as Dist does), where a
// move costs turn credits and a toll weight percent of itself. Equal
// costs go to fewer moves, then to the lower sector, so the answer is
// the same every time.
func (w *World) Routes(from, turn, weight int) map[int]Route {
	routes, _ := w.cheapest(from, turn, weight)
	return routes
}

// Detour is the way from here to sector to, a move at a time, when it
// pays fewer tolls than the game's autopilot might: the autopilot takes
// some shortest course, and the rival doesn't know which, so a detour
// is taken when every course of the fewest moves crosses more tolls
// than the cheapest way (moves cost turn credits, tolls weight
// percent) and that way is at most extra moves longer. Nil: the
// autopilot will do. The second result is the fewest moves.
func (w *World) Detour(to, turn, weight, extra int) ([]int, int) {
	dist := w.Dist()
	d, ok := dist[to]
	if !ok || d < 2 {
		return nil, d
	}
	routes, prev := w.cheapest(w.Here, turn, weight)
	best := routes[to]
	if best.Moves > d+extra || best.Tolls >= worstTolls(w, dist, to) {
		return nil, d
	}
	var path []int
	for s := to; s != w.Here; s = prev[s] {
		path = append(path, s)
	}
	slices.Reverse(path)
	return path, d
}

// worstTolls is the most tolls a course of the fewest moves to sector
// to can cross: every prefix of a shortest course is one, so it is
// counted layer by layer from here.
func worstTolls(w *World, dist map[int]int, to int) int {
	worst := map[int]int{w.Here: 0}
	layers := map[int][]int{}
	for _, s := range sortedKeys(dist) {
		layers[dist[s]] = append(layers[dist[s]], s)
	}
	for d := 0; d < dist[to]; d++ {
		for _, s := range layers[d] {
			v, ok := worst[s]
			if !ok {
				continue
			}
			for _, n := range w.warps(s) {
				if dn, ok := dist[n]; ok && dn == d+1 {
					worst[n] = max(worst[n], v+w.Toll(n))
				}
			}
		}
	}
	return worst[to]
}

// cheapest is Dijkstra's search from sector from, with each sector's
// predecessor on its cheapest way.
func (w *World) cheapest(from, turn, weight int) (map[int]Route, map[int]int) {
	routes := map[int]Route{from: {}}
	prev := map[int]int{}
	done := map[int]bool{}
	q := &routeQueue{{sector: from}}
	for q.Len() > 0 {
		it := heap.Pop(q).(routeItem)
		if done[it.sector] {
			continue
		}
		done[it.sector] = true
		ws := slices.Clone(w.warps(it.sector))
		slices.Sort(ws)
		for _, n := range ws {
			if done[n] || w.Unsafe(n) {
				continue
			}
			r := Route{Moves: it.route.Moves + 1, Tolls: it.route.Tolls + w.Toll(n)}
			c := r.Moves*turn + r.Tolls*weight/100
			if old, ok := routes[n]; ok {
				oc := old.Moves*turn + old.Tolls*weight/100
				if oc < c || oc == c && old.Moves <= r.Moves {
					continue
				}
			}
			routes[n], prev[n] = r, it.sector
			heap.Push(q, routeItem{sector: n, route: r, cost: c})
		}
	}
	return routes, prev
}

type routeItem struct {
	sector, cost int
	route        Route
}

type routeQueue []routeItem

func (q routeQueue) Len() int { return len(q) }
func (q routeQueue) Less(i, j int) bool {
	a, b := q[i], q[j]
	if a.cost != b.cost {
		return a.cost < b.cost
	}
	if a.route.Moves != b.route.Moves {
		return a.route.Moves < b.route.Moves
	}
	return a.sector < b.sector
}
func (q routeQueue) Swap(i, j int) { q[i], q[j] = q[j], q[i] }
func (q *routeQueue) Push(x any)   { *q = append(*q, x.(routeItem)) }
func (q *routeQueue) Pop() any {
	old := *q
	it := old[len(old)-1]
	*q = old[:len(old)-1]
	return it
}

// applyTolls notes toll fighters that stopped the ship before it saw
// the sector, the tolls it paid today, and the tolls piled up in the
// rival's own sectors.
func (w *World) applyTolls(typ string, line []byte) {
	switch typ {
	case events.TypeEncounter:
		var e events.Encounter
		if json.Unmarshal(line, &e) != nil || e.Kind == "ship" || e.Mode != "toll" || e.Sector == nil || e.Fighters == nil {
			return
		}
		if w.Guards == nil {
			w.Guards = map[int]Guard{}
		}
		w.Guards[*e.Sector] = Guard{Owner: e.Who, Count: *e.Fighters, Mode: e.Mode}
	case events.TypeDeployed:
		var d events.DeployedList
		if json.Unmarshal(line, &d) != nil || d.Item != "fighters" {
			return
		}
		w.Realm.Tolls = nil
		for _, s := range d.Sectors {
			if s.Owner == "personal" && s.Tolls != nil && *s.Tolls > 0 {
				if w.Realm.Tolls == nil {
					w.Realm.Tolls = map[int]int{}
				}
				w.Realm.Tolls[s.Sector] = *s.Tolls
			}
		}
	case events.TypeNotice:
		var n events.Notice
		if json.Unmarshal(line, &n) != nil || n.Kind != "toll_paid" || n.Sector == nil || n.Count == nil {
			return
		}
		if w.TollsPaid == nil {
			w.TollsPaid = map[int]int{}
		}
		w.TollsPaid[*n.Sector] += *n.Count
		w.noteToll(*n.Sector, *n.Count)
	case events.TypeDeploy:
		var d events.Deploy
		if json.Unmarshal(line, &d) == nil && d.Item == "fighters" && d.Sector != nil {
			delete(w.Realm.Tolls, *d.Sector) // collected into the credits aboard
		}
	}
}

// Uncollected is the tolls the rival's listing says its fighters in
// sector s hold, less what it has collected since.
func (w *World) Uncollected(s int) int { return w.Realm.Tolls[s] }

// TollSectors is the sectors holding tolls to collect, in order.
func (w *World) TollSectors() []int { return sortedKeys(w.Realm.Tolls) }

// TollLog is what a rival has paid at one toll stack over the days:
// the days it paid there, the last of them, and the credits in all. A
// stack paid on many days lies on a way the rival keeps working, so
// destroying it once saves every toll still to come (brain/breach.go).
type TollLog struct {
	Days int    `json:"days"`
	Last string `json:"last"`
	Paid int    `json:"paid"`
}

// noteToll adds a toll paid in sector s to its log.
func (w *World) noteToll(s, credits int) {
	if w.Tolled == nil {
		w.Tolled = map[int]*TollLog{}
	}
	l := w.Tolled[s]
	if l == nil {
		l = &TollLog{}
		w.Tolled[s] = l
	}
	if day := dayKey(w); l.Last != day {
		l.Days++
		l.Last = day
	}
	l.Paid += credits
}

// DailyToll is the tolls the rival pays in sector s on a day it pays
// there at all, and the days it has; 0, 0 for a stack it never paid.
func (w *World) DailyToll(s int) (credits, days int) {
	l := w.Tolled[s]
	if l == nil || l.Days == 0 {
		return 0, 0
	}
	return l.Paid / l.Days, l.Days
}

// ForgetToll clears sector s's log: its stack is gone (destroyed), and
// a new one there starts over.
func (w *World) ForgetToll(s int) { delete(w.Tolled, s) }

// TollShare is the percent of the sectors the rival has seen whose
// fighters, last seen, were another's toll fighters: how much of its
// map is somebody's realm. Only what it was shown (fog of war).
func (w *World) TollShare() int {
	if len(w.Sectors) == 0 {
		return 0
	}
	n := 0
	for _, s := range sortedKeys(w.Guards) {
		if g := w.Guards[s]; g.Mode == "toll" && g.Count > 0 && w.Sectors[s] != nil {
			n++
		}
	}
	return n * 100 / len(w.Sectors)
}

// diedIn notes that the ship was destroyed in sector s: whatever did
// it (mines, offensive fighters) is not a toll or guards to get past.
// A season had a merchant's breakout dare such a sector, the game's
// avoid list not yet read that day, and lose two ships there.
func (w *World) diedIn(s int) {
	if w.Deaths == nil {
		w.Deaths = map[int]string{}
	}
	w.Deaths[s] = dayKey(w)
}

// TollLeader is the owner of the most toll stacks the rival has seen,
// and the percent of the sectors it has seen that they hold: who leads
// the area race, as far as the rival can tell (fog of war). Ties go to
// the name first in order; "" for none.
func (w *World) TollLeader() (string, int) {
	if len(w.Sectors) == 0 {
		return "", 0
	}
	n := map[string]int{}
	for _, s := range sortedKeys(w.Guards) {
		if g := w.Guards[s]; g.Mode == "toll" && g.Count > 0 && g.Owner != "" && w.Sectors[s] != nil {
			n[g.Owner]++
		}
	}
	owners := make([]string, 0, len(n))
	for o := range n {
		owners = append(owners, o)
	}
	slices.Sort(owners)
	best := ""
	for _, o := range owners {
		if best == "" || n[o] > n[best] {
			best = o
		}
	}
	return best, n[best] * 100 / len(w.Sectors)
}
