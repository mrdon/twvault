package goals

import (
	"slices"

	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/knobs"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
)

// Answering the experience leader as a veteran would (bots.md,
// "Hunting the experience leader"). Experience is public in the
// rankings and a kill moves it: the victim's ship loses a tenth, its
// escape pod about half more and a day; the killer gains a quarter to
// a half of what the victim had (measured, xpdesign study). So a
// leader close to the target, surging, or busting planets for
// experience (alignment collapsing) is the prey that matters most,
// worth following to its pod and digging out of its citadel
// (digout.go).

// HuntsLeaders says whether a persona turns on the experience leader:
// any hunter, and a planet raider whose trait is to stop whoever is
// close to winning (opportunist) or to go after the top (spoiler).
func HuntsLeaders(p agent.Persona) bool {
	if knobs.K.LeaderHunt <= 0 {
		return false
	}
	if p.Hunts() {
		return true
	}
	return p.Raid >= knobs.K.PlanetRaidFrom && (p.Trait == agent.Opportunist || p.Trait == agent.Spoiler)
}

// LeaderDue says whether the rival should spend today on the leader:
// it turns on leaders and knows a contender.
func LeaderDue(w *world.World, p agent.Persona) bool {
	return HuntsLeaders(p) && len(w.Contenders()) > 0
}

// leaderScore is what leading the experience race adds to a ship as
// prey: LeaderHunt, and what a kill would take from it.
func leaderScore(t world.Prey) int {
	if !t.Contender {
		return 0
	}
	return knobs.K.LeaderHunt + max(t.Experience, 0)/100
}

// podWorth says whether an escape pod is worth attacking: its trader's
// experience is worth halving (PodFrom), and it is a contender or a
// ship the rival destroyed today (the pod it follows).
func podWorth(w *world.World, t world.Prey) bool {
	if knobs.K.LeaderHunt <= 0 || t.Experience < knobs.K.PodFrom {
		return false
	}
	return t.Contender || w.Victims[t.Name] == w.Date.Format("2006-01-02")
}

// bustRing is the sectors a trader buying experience is likely to bust
// planets in: outside FedSpace, with no planet, nearest the StarDock
// (goals/evil.go's outsideFed, seen from the StarDock), and the next
// ring out, where a careful one goes when the nearest is watched.
func bustRing(w *world.World) []int {
	dock := w.StarDock()
	if dock == 0 {
		return nil
	}
	dist := w.DistFrom(dock)
	near := -1
	var ring []int
	for _, s := range sortedDist(dist) {
		sec := w.Sectors[s]
		if w.FedSpace(s) || sec == nil || len(sec.Planets) > 0 {
			continue
		}
		if near < 0 {
			near = dist[s]
		}
		if dist[s] > near+1 {
			break
		}
		ring = append(ring, s)
	}
	return ring
}

// sortedDist lists a distance map's sectors nearest first, then by
// number.
func sortedDist(dist map[int]int) []int {
	out := make([]int, 0, len(dist))
	for s := range dist {
		out = append(out, s)
	}
	slices.SortFunc(out, func(a, b int) int {
		if dist[a] != dist[b] {
			return dist[a] - dist[b]
		}
		return a - b
	})
	return out
}

// leaderWeights is what probing a sector is worth for the contenders
// on top of probeWeights: where each was seen lately and round it,
// and the bust ring while one busts planets.
func leaderWeights(w *world.World) map[int]int {
	out := map[int]int{}
	cs := w.Contenders()
	if len(cs) == 0 {
		return out
	}
	busting := false
	for _, n := range cs {
		busting = busting || w.Busting(n)
		s := w.Others[n]
		if s == nil {
			if st := w.Standings[n]; st != nil && st.Seen != 0 {
				out[st.Seen] = max(out[st.Seen], probeLeader)
			}
			continue
		}
		out[s.Sector] = max(out[s.Sector], probeLeader)
		for _, x := range w.Neighbours(s.Sector) {
			out[x] = max(out[x], probeLeader/2)
		}
	}
	if busting {
		for _, s := range bustRing(w) {
			out[s] = max(out[s], probeRing)
		}
	}
	return out
}

// bedUnknown says whether some contender's planet is not known: a
// contender that sleeps in a citadel is in no sector display, so the
// hunter looks for its planet where it has never looked.
func bedUnknown(w *world.World) bool {
	for _, n := range w.Contenders() {
		if leaderPlanet(w, n) == nil {
			return true
		}
	}
	return false
}

// Probe weights for the experience race.
const (
	probeLeader = 20 // where a contender was seen lately (half next door)
	probeRing   = 8  // a bust ring sector while a contender busts planets
	probeUnseen = 4  // a sector never displayed, while a contender's planet is unknown
	// leaderProbeSpend is how many times ProbeSpend a hunter spends on
	// probes while it knows a contender: stopping a win is worth more
	// than any ship's cargo.
	leaderProbeSpend = 3
)
