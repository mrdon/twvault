package goals

import (
	"context"

	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/world"
)

// Where and how a careful rival hides for the night (Park).

// chartLane asks the course plotter for one lane course (no turns; a
// handful a game, once each, never a sweep of the map) and remembers
// its sectors as lane.
func chartLane(ctx context.Context, r *agent.Rival, route [2]int) error {
	d, err := r.Do(ctx, "plot", map[string]any{"from": route[0], "to": route[1]})
	var path []int
	if err == nil && d != nil {
		path = d.Path
	}
	r.W.ChartLane(route, path)
	r.Logf("park: space lane %d->%d: %v", route[0], route[1], path)
	return nil // a course not found is no reason to stop parking
}

// parkStyle draws tonight's kind of hiding place by the persona, so a
// rival is not predictable: the careful lean to bubbles, explorers to
// corridors, the bold to any quiet sector.
func parkStyle(r *agent.Rival) world.ParkStyle {
	c := r.P.Caution()
	weights := []int{1 + max(0, 10-c), 1 + c, 1 + (r.P.Explore+c)/2}
	styles := []world.ParkStyle{world.OffLane, world.InBubble, world.Corridor}
	n := r.Rand.IntN(weights[0] + weights[1] + weights[2])
	for i, wt := range weights {
		if n < wt {
			return styles[i]
		}
		n -= wt
	}
	return world.OffLane
}

func styleName(s world.ParkStyle) string {
	if s == world.OffLane {
		return "off-lane"
	}
	return string(s)
}

// backdoorTest checks a bubble or corridor for a back door the first
// time the rival relies on it, to sleep there or to found a planet:
// with its entrances avoided, the course plotter should find no way in
// from sector 1. A course found is a
// back door (a one-way warp in the rival never saw). The rival's own
// avoids are put back as they were. ok false: don't hide there.
func backdoorTest(ctx context.Context, r *agent.Rival, spot int) (bool, error) {
	w := r.W
	key, gates := w.SpotKey(spot)
	if key == 0 || w.Confirmed[key] || w.Backdoor[key] || spot == 1 {
		// Nothing to test, or tested: a known back door only loses the
		// spot its bonus (ParkSpotStyled), so it is chosen on its merits.
		return true, nil
	}
	before := w.AvoidList()
	added := false
	for _, s := range gates {
		if !w.Avoids[s] {
			added = true
			if _, err := r.Do(ctx, "avoid", map[string]any{"sector": s}); err != nil {
				r.Logf("park: avoid %d: %v", s, err)
			}
		}
	}
	d, perr := r.Do(ctx, "plot", map[string]any{"from": 1, "to": spot})
	if added {
		if _, err := r.Do(ctx, "avoid", map[string]any{"clear": true}); err != nil {
			r.Logf("park: avoid clear: %v", err)
		}
		for _, s := range before {
			if _, err := r.Do(ctx, "avoid", map[string]any{"sector": s}); err != nil {
				r.Logf("park: avoid %d: %v", s, err)
			}
		}
	}
	switch {
	case perr == nil && d != nil && len(d.Path) > 0:
		if w.Backdoor == nil {
			w.Backdoor = map[int]bool{}
		}
		w.Backdoor[key] = true
		w.Forget()
		r.Logf("park: a back door into %d past %v: %v", spot, gates, d.Path)
		return false, nil
	case agent.NoRoute(perr):
		if w.Confirmed == nil {
			w.Confirmed = map[int]bool{}
		}
		w.Confirmed[key] = true
		r.Logf("park: no way into %d but past %v: confirmed", spot, gates)
	}
	return true, nil
}

// guardsToLeave is how many fighters to leave guarding the ship (the
// rest stay aboard), 0 for none. Guards fight about 2:1 and stop any
// hunter without photons. A few against a known threat once stayed
// aboard instead (a pirate walks through 50-90 guards), but a ship
// with none out is shown to every ether probe and holo scan, and in a
// 7-day game a player found all three rivals so and killed each; any
// fighter kills a probe. So all go out, however few, except in a game
// with photon missiles, which put guards out of action but not the
// ship's own fighters: half stay aboard, and half of fewer than
// minGuards is nothing. Park never leaves them in a space lane (an
// escape pod's way).
func guardsToLeave(r *agent.Rival) int {
	n := r.W.Fighters()
	if n <= 0 {
		return 0
	}
	if r.W.PhotonsOn() {
		if n /= 2; n < minGuards {
			return 0
		}
	}
	return n
}
