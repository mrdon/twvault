package goals

import (
	"context"
	"slices"

	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/knobs"
)

// A hunter's ether probes (1.03d, measured in the rival lab): a probe
// costs no turns and about 3,000 credits, follows the game's shortest
// course to the sector it is sent to and shows every sector it enters,
// traders, planets and fighters as a sector display does, then
// self-destructs there. Fighters in a sector it enters destroy it,
// whatever their number or mode, and tell their owner
// (probe_destroyed). Ships don't move while the hunter plays (players
// take turns), so what a probe shows stays true for the rest of its
// session: a ship seen is a ship found.
//
// A veteran sends tens a day and spends turns only to strike, so each
// probe goes where its route covers the most the hunter hasn't looked
// at today, weighted by where ships are likely to be.

// Weights of a sector on a probe's route, when not looked at today.
const (
	probeSector  = 1  // any sector: a ship may be parked anywhere
	probePort    = 1  // more for a port: traders dock there
	probePair    = 3  // more for a port of a known pair: traders work them
	probeBubble  = 2  // more for a bubble or corridor: ships hide there overnight
	probeStale   = 10 // more where a trader was seen in the last ThreatDays (half next door, a quarter two away)
	probeEvil    = 5  // more again for an evil one (cash aboard)
	probeMinGain = 10 // below this no probe goes out: about a lane of quiet sectors
	// probeLosses is the probes destroyed on their way from one sector
	// after which no more go out from there today: the game's courses
	// from one place share their first warps, so the fighters that
	// destroyed them lie across most of the rest (seasons: a hunter
	// lost eleven in a row past one sector).
	probeLosses = 3
)

// probe sends one probe; sent false when none went out (nothing worth
// one, or none aboard).
func (p *prowl) probe(ctx context.Context, r *agent.Rival) (sent bool, err error) {
	w := r.W
	if p.lost[w.Here] >= probeLosses {
		return false, nil
	}
	dest, route, gain := probeDest(r, p.looked)
	if dest == 0 || gain < probeMinGain {
		// What is left would show a few quiet sectors: not worth
		// 3,000 credits.
		return false, nil
	}
	p.probes++
	p.looked[dest] = true
	r.Logf("hunt: probing %d, worth %d", dest, gain)
	ok, err := sendProbe(ctx, r, dest, route)
	if !ok {
		p.probes = huntProbes(w, r.P) // out of probes: stop asking
	}
	for _, s := range w.Probe.Route {
		p.looked[s] = true
	}
	if got := w.Probe.Route; ok && (len(got) == 0 || got[len(got)-1] != dest) {
		if p.lost == nil {
			p.lost = map[int]int{}
		}
		p.lost[w.Here]++
		p.lostAll++
	}
	return true, err
}

// sendProbe sends a probe to dest along the route the rival expects
// (nil if unknown), logs what it saw and reckons where it died if it
// fell short. ok false: none was sent.
func sendProbe(ctx context.Context, r *agent.Rival, dest int, route []int) (ok bool, err error) {
	w := r.W
	before := w.Probes()
	w.Probe.Route, w.Probe.DiedIn = nil, 0
	d, err := r.Do(ctx, "probe", map[string]any{"sector": dest})
	if d == nil || !d.OK && w.Probes() >= before {
		return false, err // none went out: none aboard, or no such sector
	}
	if w.Status.Gear != nil && w.Probes() == before {
		w.Status.Gear.EtherProbes-- // the status after it didn't say
	}
	// Refused with one fewer aboard: it died entering its first sector,
	// so it reported none. The guesses below are for a scan that did not
	// name where it died.
	got := w.Probe.Route
	switch {
	case len(got) > 0 && got[len(got)-1] == dest:
		r.Logf("hunt: probe to %d: %d sectors", dest, len(got))
	case w.Probe.DiedIn != 0:
		// The scan named it; world noted it lost.
		r.Logf("hunt: probe to %d destroyed entering %d: someone's fighters", dest, w.Probe.DiedIn)
	case lostAt(route, got) != 0 && len(got) > 0 || len(route) == 1 && len(got) == 0:
		s := lostAt(route, got)
		w.ProbeLost(s)
		r.Logf("hunt: probe to %d destroyed entering %d: someone's fighters", dest, s)
	case len(got) > 0:
		w.ProbeEnded(got[len(got)-1])
		r.Logf("hunt: probe to %d destroyed past %d", dest, got[len(got)-1])
	case len(route) > 0:
		// It died in the first sector of its course. Most likely the
		// one expected: if not, the next probe that dies so names the
		// next, until none is left that kills them.
		w.ProbeLost(route[0])
		r.Logf("hunt: probe to %d destroyed leaving %d, by %d it seems", dest, w.Here, route[0])
	default:
		r.Logf("hunt: probe to %d destroyed leaving %d", dest, w.Here)
	}
	return true, nil
}

// lostAt is the sector a probe died entering: the next on the route
// expected, when what it reported is that route's start; 0 if unknown.
func lostAt(route, got []int) int {
	if len(got) >= len(route) || !slices.Equal(route[:len(got)], got) {
		return 0
	}
	return route[len(got)]
}

// probeDest is the sector to send a probe to: the one whose course
// from here, over the warps the rival knows, gains most (probeWorth
// summed over the sectors on it), the nearest of equals. route is the
// course (here excluded), gain its worth. A probe dies entering
// fighters, so no course goes through a sector where they were seen.
func probeDest(r *agent.Rival, looked map[int]bool) (dest int, route []int, gain int) {
	w := r.W
	worth := probeWeights(r)
	prev := map[int]int{w.Here: w.Here}
	sum, hops := map[int]int{w.Here: 0}, map[int]int{w.Here: 0}
	order := []int{}
	queue := []int{w.Here}
	for len(queue) > 0 {
		s := queue[0]
		queue = queue[1:]
		order = append(order, s)
		if s != w.Here && w.ProbeEnds(s) {
			continue // probes die past it, the rival doesn't know where
		}
		ws := slices.Clone(w.Warps(s))
		slices.Sort(ws)
		for _, n := range ws {
			if _, seen := prev[n]; seen || w.ProbeStops(n) {
				continue
			}
			prev[n], sum[n], hops[n] = s, sum[s], hops[s]+1
			if !looked[n] {
				sum[n] += worth(n)
			}
			queue = append(queue, n)
		}
	}
	// The game plots a probe's course over warps the rival may not know:
	// a sector at least as near by way of one where probes died lately
	// is likely reached that way, and the probe lost.
	here := w.Dist()
	var deaths []map[int]int
	var at []int
	for _, x := range w.ProbeDeaths() {
		if d, ok := here[x]; ok {
			deaths, at = append(deaths, w.DistFrom(x)), append(at, d)
		}
	}
	risky := func(s int) bool {
		for i, dx := range deaths {
			if d, ok := dx[s]; ok && d > 0 && at[i]+d <= hops[s] {
				return true
			}
		}
		return false
	}
	for _, s := range order {
		if s != w.Here && sum[s] > gain && !looked[s] && !risky(s) {
			dest, gain = s, sum[s]
		}
	}
	for s := dest; dest != 0 && s != w.Here; s = prev[s] {
		route = append([]int{s}, route...)
	}
	return dest, route, gain
}

// probeWeights returns what a sector not looked at today is worth on a
// probe's route. Fog of war: only what the hunter has seen.
func probeWeights(r *agent.Rival) func(int) int {
	w := r.W
	stale := map[int]int{}
	for _, t := range w.Prey(knobs.K.ThreatDays) {
		if t.Age < 1 || t.Rested && t.Grudge == 0 {
			continue
		}
		v := probeStale
		if evilBonus(w, t.Name) > 0 {
			v += probeEvil
		}
		// A trader parks for the night a move or two from where it
		// works (goals/park.go): its neighbours count, less.
		stale[t.Sector] = max(stale[t.Sector], v)
		for _, n := range w.Neighbours(t.Sector) {
			stale[n] = max(stale[n], v/2)
			for _, m := range w.Neighbours(n) {
				stale[m] = max(stale[m], v/4)
			}
		}
	}
	pairs := map[int]bool{}
	for _, pr := range w.Pairs() {
		pairs[pr.Buy], pairs[pr.Sell] = true, true
	}
	bubbles := map[int]bool{}
	for _, s := range w.BubbleSectors() {
		bubbles[s] = true
	}
	dock := w.StarDock()
	leader := leaderWeights(w)
	search := bedUnknown(w)
	return func(s int) int {
		if w.FedSpace(s) || s == dock {
			return 0 // no ship there may be attacked
		}
		v := probeSector + max(stale[s], leader[s])
		if search && w.Sectors[s] == nil && w.Scanned[s] == nil {
			v += probeUnseen
		}
		switch {
		case pairs[s]:
			v += probePair
		case w.Ports[s] != nil && w.Ports[s].Class > 0:
			v += probePort
		}
		if bubbles[s] || w.IsCorridor(s) {
			v += probeBubble // where ships hide overnight
		}
		return v
	}
}
