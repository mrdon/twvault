package goals

import (
	"context"
	"slices"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/knobs"
)

// prowl looks for ships where traders work: the ports of the pairs the
// hunter knows. Ether probes go first (they cost no turns and report
// every sector on their way), then long autopilot trips from lane to
// lane (the autopilot shows every sector it passes, traders and all),
// with a holo scan at each stop when the ship has a scanner. It stops
// after knobs.K.ProwlTurns, so looking never eats the day.
type prowl struct {
	start  int
	probes int
	dest   int
	looked map[int]bool // lane sectors probed, visited or scanned from today
}

// step takes one step; ok false: done looking for today.
func (p *prowl) step(ctx context.Context, r *agent.Rival) (ok bool, err error) {
	w := r.W
	if p.looked == nil {
		p.start, p.looked = w.Turns(), map[int]bool{}
	}
	if p.start-w.Turns() >= knobs.K.ProwlTurns {
		return false, nil
	}
	if w.Probes() > 0 && p.probes < knobs.K.HuntProbes {
		if s := p.lane(r, 5); s != 0 {
			p.probes++
			p.looked[s] = true
			d, err := r.Do(ctx, "probe", map[string]any{"sector": s})
			if d != nil && d.OK {
				r.Logf("hunt: probe to %d", s)
				w.Status.Gear.EtherProbes--
			} else {
				p.probes = knobs.K.HuntProbes // out of probes: stop asking
			}
			return true, err
		}
	}
	if w.Here == p.dest || p.dest == 0 {
		p.looked[w.Here] = true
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
