package assist

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/world"
)

// maxPairs is how many known pairs the menu lists.
const maxPairs = 8

// terra is Sol's sector, where colonists are taken on.
const terra = 1

func (h *helper) publish() {
	if h.show != nil {
		h.show(h.view())
	}
}

func (h *helper) view() View {
	w := h.w
	v := View{Ready: h.ready(), Sector: w.Here, Note: h.note.note, NoteKind: h.note.kind, Report: h.report,
		Settings: Settings{Keep: h.nb.Keep, Haggle: h.nb.haggle()}, Ship: ship(h.self),
		Port: h.port()}
	if e := h.errand; e != nil {
		r := &Running{Label: e.label(), Progress: e.progress(), Stopping: e.stopping()}
		if k := e.reserve(); k > 0 {
			r.Progress = strings.TrimPrefix(r.Progress+", keeping "+num(k)+" turns", ", ")
		}
		v.Running = r
	}
	hops := h.hopsFrom(w.Here)
	pairs := h.knownPairs(hops)
	planets := h.planets(hops)

	// What follows from where the player is: numbered, first.
	var here []Item
	// Every pair this port is in, by the hops to the other end (the
	// same for each, next door: then by its sector).
	var mine []world.Pair
	for _, p := range pairs {
		if (p.Buy == w.Here || p.Sell == w.Here) && !h.hazard(p.Buy) && !h.hazard(p.Sell) {
			mine = append(mine, p)
		}
	}
	other := func(p world.Pair) int { return p.Buy + p.Sell - w.Here }
	slices.SortStableFunc(mine, func(a, b world.Pair) int {
		return cmp.Or(cmp.Compare(hopsTo(hops, other(a)), hopsTo(hops, other(b))), cmp.Compare(other(a), other(b)))
	})
	for _, p := range mine {
		here = append(here, h.pairItem(p, hops, "Pair trade from here"))
	}
	for _, p := range planets {
		if w.Here == terra || w.Here == p.Sector {
			it := h.colonizeItem(p, hops)
			it.Label = "Colonize " + p.Name
			here = append(here, it)
		}
	}
	// Again, unless it would repeat what is already offered here.
	// Nor when it would head for a hazard, or do nothing.
	if a := h.again; a != nil && !slices.ContainsFunc(here, func(it Item) bool { return it.ID == a.id }) && !h.againUseless() {
		here = append(here, Item{ID: "again", Label: "Again: " + a.label})
	}
	if path := h.unexplored(); path != nil {
		to := path[len(path)-1]
		here = append(here, Item{ID: "explore", Label: "Explore from here",
			Detail: fmt.Sprintf("nearest unexplored: %d, %s", to, plural(len(path), "hop")),
			Asks:   h.exploreAsks()})
	}
	here = here[:min(len(here), 9)]
	for i := range here {
		here[i].Key = fmt.Sprint(i + 1)
	}
	v.add(SectionHere, "From here", here)

	keys := listKeys()
	var items []Item
	for _, p := range pairs[:min(len(pairs), maxPairs)] {
		it := h.pairItem(p, hops, "")
		it.Key, keys = keys[0], keys[1:]
		items = append(items, it)
	}
	v.add(SectionPairs, "Port pairs you know", items)
	items = nil
	for _, p := range planets {
		if len(keys) == 0 {
			break
		}
		it := h.colonizeItem(p, hops)
		it.Key, keys = keys[0], keys[1:]
		items = append(items, it)
	}
	v.add(SectionPlanets, "Your planets", items)

	v.add(SectionCommands, "Commands", []Item{
		{ID: "goto", Key: "G", Label: "Go to a sector", Asks: []Ask{{Prompt: "Sector"}, h.keepAsk()}},
		{ID: "explore", Key: "X", Label: "Explore", Detail: "the nearest unexplored sectors, one after another",
			Asks: h.exploreAsks()},
	})
	v.add(SectionReports, "Reports", []Item{
		{ID: "path", Key: "P", Label: "Path to a sector", Asks: []Ask{{Prompt: "Sector"}}},
		{ID: "ports", Key: "R", Label: "Ports you know"},
		{ID: "deadends", Key: "D", Label: "Dead ends and tunnels"},
		{ID: "hazards", Key: "Z", Label: "Hazards", Detail: "sectors the helper keeps out of"},
	})
	v.add(SectionSettings, "Settings", []Item{
		{ID: "haggle", Key: "H", Label: "Haggle: " + h.nb.haggle(), Detail: "best or quick",
			Asks: []Ask{{Prompt: "Haggle", Default: h.nb.haggle(), Choices: []string{haggleBest, haggleQuick}}}},
		{ID: "forget", Key: "U", Label: "Forget a hazard", Asks: []Ask{{Prompt: "Sector to forget"}}},
	})
	return v
}

func (v *View) add(id, title string, items []Item) {
	if len(items) > 0 {
		v.Sections = append(v.Sections, Section{ID: id, Title: title, Items: items})
	}
}

// ship is the player's own state, for a front end's sidebar.
func ship(w *world.World) *Ship {
	s := w.Status
	if s.Sector == nil && s.Turns == nil && s.Credits == nil && s.Holds == nil {
		return nil
	}
	// A copy: the View goes to a front end on another goroutine.
	var cargo *events.Cargo
	if s.Cargo != nil {
		c := *s.Cargo
		cargo = &c
	}
	return &Ship{Sector: s.Sector, Turns: s.Turns, Credits: s.Credits, Holds: s.Holds,
		HoldsEmpty: s.HoldsEmpty, Cargo: cargo, Colonists: s.Colonists, Fighters: s.Fighters,
		Shields: s.Shields, Alignment: s.Alignment, Experience: s.Experience, ShipType: s.ShipType}
}

func (h *helper) keepAsk() Ask {
	return Ask{Prompt: "Keep turns", Default: fmt.Sprint(h.nb.Keep)}
}

func (h *helper) exploreAsks() []Ask {
	return []Ask{{Prompt: "Sectors to explore", Default: fmt.Sprint(defaultExplore)}, h.keepAsk()}
}

// pairItem offers to trade a pair.
func (h *helper) pairItem(p world.Pair, hops map[int]int, label string) Item {
	if label == "" {
		label = fmt.Sprintf("%d ⇄ %d", p.Buy, p.Sell)
	} else {
		label = fmt.Sprintf("%s: %d ⇄ %d", label, p.Buy, p.Sell)
	}
	detail := product(p.Product)
	if p.Back != "" {
		detail += ", " + product(p.Back) + " back"
	}
	switch n := min(hopsTo(hops, p.Buy), hopsTo(hops, p.Sell)); {
	case h.hazard(p.Buy) || h.hazard(p.Sell):
		detail += " · avoided" // listed, as a fact; it won't run
	case n == unreachable:
		detail += " · no known route" // the game's autopilot may still find one
	case n == 0:
		detail += " · here"
	default:
		detail += " · " + plural(n, "hop")
	}
	return Item{ID: fmt.Sprintf("pair:%d:%d", p.Buy, p.Sell), Label: label, Detail: detail,
		Asks: []Ask{{Prompt: "Rounds", Default: fmt.Sprint(defaultRounds)}, h.keepAsk()}}
}

// planets is the player's own planets the notebook knows, nearest
// first. Only its own planet events put one there (world.Estate).
func (h *helper) planets(hops map[int]int) []world.Planet {
	var out []world.Planet
	for _, p := range h.w.Estate.Planets {
		out = append(out, *p)
	}
	slices.SortStableFunc(out, func(a, b world.Planet) int {
		return cmp.Or(cmp.Compare(hopsTo(hops, a.Sector), hopsTo(hops, b.Sector)), cmp.Compare(a.Sector, b.Sector),
			cmp.Compare(a.Name, b.Name))
	})
	return out
}

func (h *helper) colonizeItem(p world.Planet, hops map[int]int) Item {
	var where []string
	for _, s := range []struct {
		name string
		n    int
	}{{"Terra", hopsTo(hops, terra)}, {p.Name, hopsTo(hops, p.Sector)}} {
		if s.n == unreachable {
			where = append(where, s.name+": no known route")
		} else {
			where = append(where, s.name+": "+plural(s.n, "hop"))
		}
	}
	return Item{ID: fmt.Sprintf("colonize:%d:%d:%s", p.Sector, p.Number, p.Name),
		Label: fmt.Sprintf("Colonize %s (sector %d)", p.Name, p.Sector), Detail: strings.Join(where, ", "),
		Asks: []Ask{{Prompt: "Trips", Default: fmt.Sprint(h.nb.trips())},
			{Prompt: "Work on", Default: product(h.nb.group()), Choices: groupChoices()}, h.keepAsk()}}
}

// knownPairs is the pairs the player knows, each once (a pair that
// trades both ways is listed from either end), nearest first: a fact
// about the map, not advice on which pays best.
func (h *helper) knownPairs(hops map[int]int) []world.Pair {
	seen := map[[2]int]bool{}
	var out []world.Pair
	for _, p := range h.w.Pairs() {
		k := [2]int{min(p.Buy, p.Sell), max(p.Buy, p.Sell)}
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, p)
	}
	slices.SortStableFunc(out, func(a, b world.Pair) int {
		return cmp.Or(cmp.Compare(min(hopsTo(hops, a.Buy), hopsTo(hops, a.Sell)), min(hopsTo(hops, b.Buy), hopsTo(hops, b.Sell))),
			cmp.Compare(min(a.Buy, a.Sell), min(b.Buy, b.Sell)))
	})
	return out
}

// pairOf finds the known pair of two sectors, either way round.
func (h *helper) pairOf(a, b int) (world.Pair, bool) {
	for _, p := range h.w.Pairs() {
		if p.Buy == a && p.Sell == b || p.Buy == b && p.Sell == a {
			return p, true
		}
	}
	return world.Pair{}, false
}

// unreachable sorts after every reachable distance.
const unreachable = 1 << 20

func hopsTo(hops map[int]int, s int) int {
	if n, ok := hops[s]; ok {
		return n
	}
	return unreachable
}

// warpsOf is a sector's warps out: as displayed, or else the courses
// seen to leave it (the autopilot flies through sectors without
// displaying them; assist.go learnCourse).
func warpsOf(w *world.World, s int) []int {
	ws := w.Links[s]
	if sec := w.Sectors[s]; sec != nil && len(sec.Warps) > 0 {
		ws = sec.Warps
	}
	ws = slices.Clone(ws)
	slices.Sort(ws)
	return ws
}

// routes is a breadth-first search over the warps the player knows:
// hops to every sector reachable from from, and each one's previous
// sector on a shortest route (ties to the lower sector). Sectors the
// ship was hurt in, or the game avoids, are never on a route.
func (h *helper) routes(from int) (hops, prev map[int]int) {
	w := h.w
	if from == 0 {
		return nil, nil
	}
	hops, prev = map[int]int{from: 0}, map[int]int{}
	queue := []int{from}
	for len(queue) > 0 {
		s := queue[0]
		queue = queue[1:]
		for _, n := range warpsOf(w, s) {
			if _, ok := hops[n]; !ok && !h.unsafe(n) {
				hops[n], prev[n] = hops[s]+1, s
				queue = append(queue, n)
			}
		}
	}
	return hops, prev
}

func (h *helper) hopsFrom(from int) map[int]int {
	hops, _ := h.routes(from)
	return hops
}

// route is the known route from one sector to another, both included,
// or nil.
func (h *helper) route(from, to int) []int {
	hops, prev := h.routes(from)
	if _, ok := hops[to]; !ok {
		return nil
	}
	path := []int{to}
	for s := to; s != from; {
		s = prev[s]
		path = append([]int{s}, path...)
	}
	return path
}

// product names a product as the game does.
func product(p string) string {
	words := strings.Split(p, "_")
	for i, w := range words {
		if w != "" {
			words[i] = strings.ToUpper(w[:1]) + w[1:]
		}
	}
	return strings.Join(words, " ")
}

func plural(n int, what string) string {
	if n == 1 {
		return "1 " + what
	}
	return num(n) + " " + what + "s"
}

// num writes a count with thousands separators, as the game does.
func num(n int) string { return strings.TrimPrefix(signed(int64(n)), "+") }

// againUseless says whether Again would head for a hazard, or go to
// where the ship already is.
func (h *helper) againUseless() bool {
	a := h.again
	var x, y int
	switch {
	case strings.HasPrefix(a.id, "pair:"):
		if _, err := fmt.Sscanf(a.id, "pair:%d:%d", &x, &y); err == nil {
			return h.hazard(x) || h.hazard(y)
		}
	case a.id == "goto":
		if n, err := h.sector(answer(a.answers, 0)); err == nil {
			return h.hazard(n) || n == h.w.Here
		}
	}
	return false
}
