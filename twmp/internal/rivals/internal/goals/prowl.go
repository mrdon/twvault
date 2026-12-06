package goals

import (
	"context"
	"slices"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/knobs"
)

// prowl looks for ships where traders work. Ether probes go first, up
// to huntProbes a day: they cost no turns and report every sector on
// their way, so each goes where its route shows the most of what the
// hunter hasn't looked at today (probe.go). Then, for a share of
// knobs.K.ProwlTurns (all of it if no probe went out), long autopilot
// trips from lane to lane (the autopilot shows every sector it passes,
// traders and all): first where each trader was seen in the last few
// days (stale), then the ports of the pairs the hunter knows, with a
// holo scan at each stop when the ship has a scanner.
type prowl struct {
	start   int
	probes  int
	dest    int
	looked  map[int]bool // sectors probed, visited or scanned from today
	dense   map[int]bool // sectors density-scanned from today
	bubbles int          // bubbles looked in today
	lost    map[int]int  // probes destroyed on their way, by the sector they left
	lostAll int          // and in all
}

// blip is a sector next door a density scan hinted holds a ship, not
// yet looked at and safe to enter, or 0.
func (p *prowl) blip(r *agent.Rival) int {
	w := r.W
	for _, s := range w.Neighbours(w.Here) {
		if w.Blip(s) && !p.looked[s] && !w.Unsafe(s) && !w.FedSpace(s) {
			p.looked[s] = true
			return s
		}
	}
	return 0
}

// step takes one step; ok false: done looking for today.
func (p *prowl) step(ctx context.Context, r *agent.Rival) (ok bool, err error) {
	w := r.W
	if p.looked == nil {
		p.start, p.looked = w.Turns(), map[int]bool{}
	}
	if p.probes < huntProbes(w, r.P) && w.Probes() > 0 {
		if sent, err := p.probe(ctx, r); sent {
			return true, err
		}
	}
	walk := knobs.K.ProwlTurns
	if p.probes > 0 && 2*p.lostAll < p.probes {
		// The probes saw most of what a walk would. Not where fighters
		// destroyed most of them (a warlord's realm): walk as before.
		walk = walk * knobs.K.ProwlProbed / 10
	}
	if p.start-w.Turns() >= walk {
		return false, nil
	}
	if w.Here == p.dest || p.dest == 0 {
		p.looked[w.Here] = true
		if w.Scanner() != "" && !p.dense[w.Here] {
			// A density scan costs no turns: a blip next door is
			// worth the move to see who it is.
			if p.dense == nil {
				p.dense = map[int]bool{}
			}
			p.dense[w.Here] = true
			_, err := r.Do(ctx, "scan", map[string]any{"kind": "density"})
			return true, err
		}
		if s := p.blip(r); s != 0 {
			p.dest = s
			r.Logf("hunt: a blip in %d: going to look", s)
			d, err := r.Do(ctx, "move", map[string]any{"sector": s})
			if d != nil && !d.OK {
				p.looked[s] = true
			}
			return true, err
		}
		if w.Scanner() == "holo" && !p.looked[-w.Here] {
			p.looked[-w.Here] = true // scanned from here
			_, err := r.Do(ctx, "scan", map[string]any{"kind": "holo"})
			return true, err
		}
		if p.dest = p.lane(r, 3); p.dest == 0 {
			return false, nil
		}
		r.Logf("hunt: prowling to %d", p.dest)
	}
	d, err := r.Do(ctx, "move", map[string]any{"sector": p.dest})
	if d != nil && !d.OK && d.Reason != events.ReasonStopped && d.Reason != events.ReasonBlocked {
		p.looked[p.dest] = true // no way there: look elsewhere
		p.dest = 0
	}
	return true, err
}

// lane picks a port sector of a known pair not looked at today, at
// least from moves away when one is, by the rival's seeded source so
// hunters spread out: 0 if none is left.
func (p *prowl) lane(r *agent.Rival, from int) int {
	w := r.W
	dist := w.Dist()
	// Where traders were seen lately first: that is where they work.
	if s := stale(r, p.looked, dist); s != 0 {
		return s
	}
	if p.bubbles < 2 {
		if s := bubbleLook(r, p.looked); s != 0 {
			p.bubbles++
			return s
		}
	}
	var near, far []int
	for _, pr := range w.Pairs() {
		for _, s := range []int{pr.Buy, pr.Sell} {
			d, ok := dist[s]
			if p.looked[s] || w.FedSpace(s) || !ok || slices.Contains(near, s) || slices.Contains(far, s) {
				continue
			}
			if d >= from {
				far = append(far, s)
			} else {
				near = append(near, s)
			}
		}
	}
	pick := far
	if len(pick) == 0 {
		pick = near
	}
	if len(pick) == 0 {
		return 0
	}
	slices.Sort(pick)
	return pick[r.Rand.IntN(len(pick))]
}
