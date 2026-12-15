package assist_test

import (
	"slices"

	"github.com/mrdon/twvault/internal/events"
)

// More of the fake game (fake_test.go): scans, typing and the port's
// questions, its own routes, and what was sent.

// scan is a long range scan's event from here. Call with g.mu held. A
// holo scan costs a turn, as 1.03d's does.
func (g *fakeGame) scan(kind string) map[string]any {
	var ss []map[string]any
	for _, s := range g.warps[g.here] {
		if kind == "holo" {
			v := g.sector(s)
			delete(v, "type")
			delete(v, "warps")
			for k, x := range g.holo[s] {
				v[k] = x
			}
			ss = append(ss, v)
			continue
		}
		d := g.mass[s]
		if g.trade[s] != "" || s == g.dock {
			d += 100
		}
		v := map[string]any{"sector": s, "density": d, "warp_count": len(g.warps[s])}
		if g.anomaly[s] {
			v["anomaly"] = true
		}
		ss = append(ss, v)
	}
	if kind == "holo" {
		g.turns--
	}
	return map[string]any{"type": events.TypeScan, "kind": kind, "sectors": ss}
}

// typed is the turn of the player typing keys at the prompt, the
// prompt line then showing line.
func (g *fakeGame) typed(keys, line string) {
	g.mu.Lock()
	g.keys, g.line = keys, line
	g.mu.Unlock()
	g.wait(nil, nil)
}

// ask leaves the game at a port's question, as a player trading by hand
// does after docking (P, T): q is its trade event (step quantity or
// offer, product, side, ...).
func (g *fakeGame) ask(q map[string]any) {
	g.mu.Lock()
	q["type"] = events.TypeTrade
	g.question, g.prompt = q, events.PromptPortHaggle
	g.mu.Unlock()
	g.wait([]map[string]any{q}, nil)
}

// route is the game's own shortest route, from the whole map, around
// the sectors it avoids (all but the destination), as its plotter's.
func (g *fakeGame) route(from, to int) []int {
	prev := map[int]int{from: from}
	queue := []int{from}
	for len(queue) > 0 {
		s := queue[0]
		queue = queue[1:]
		if s == to {
			path := []int{to}
			for s != from {
				s = prev[s]
				path = append([]int{s}, path...)
			}
			return path
		}
		for _, n := range g.warps[s] {
			if _, ok := prev[n]; !ok && (!g.avoid[n] || n == to) {
				prev[n] = s
				queue = append(queue, n)
			}
		}
	}
	return nil
}

func (g *fakeGame) commands() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return slices.Clone(g.sent)
}

func (g *fakeGame) forget() {
	g.mu.Lock()
	g.sent = nil
	g.mu.Unlock()
}

// away are the prompts the fake's command-prompt actions refuse at.
var away = map[string]bool{events.PromptPlanet: true, events.PromptCitadel: true,
	events.PromptStardock: true, events.PromptComputer: true}
