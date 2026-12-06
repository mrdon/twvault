package brain

import (
	"context"
	"slices"

	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/goals"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/knobs"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
)

// A rival walled in by the sectors it keeps out of (guards it judged
// too costly, sectors the game avoids since a ship died) would sit
// there for days: calibration seasons had a pod stranded 14 days
// behind two guarded exits, a trader with 2.2M in its citadel treasury
// sat in a dead end behind 65 toll fighters, and another, 3,599 aboard,
// in a bubble behind a 300-credit toll. breach (breach.go) keeps money
// and fighters back for the day's work; walled in, there is no day's
// work. A veteran pays or fights through the cheapest wall, and a pod
// with nothing to pay keeps trying until it gets past, or is destroyed
// and starts over the next day in a new ship.

// boxedReach is the fewest sectors a rival with no StarDock known must
// be able to reach not to count as walled in.
const boxedReach = 40

// breakouts is the tries a day at breaking out (plan, merchant.go).
const breakouts = 2

// breakMargin is the fighters, in tenths of the guards, a walled-in
// rival fights with. Guards fight about 2:1 (goals/park.go); breach's
// GuardMargin (3:1) keeps a margin for an ordinary day, which left a
// merchant with 136 fighters walled in by 60 guards for days.
const breakMargin = 22

// Boxed says whether the rival is walled in, with a wall it could
// break: the StarDock, known and not itself unsafe, is out of reach
// over the warps it will take; or, with none known, the few sectors in
// reach are all explored (a new trader's are not: it explores).
//
// A wall where no guards were ever seen is a stale mark (a hail, a
// sector the game avoided once), not guards: Boxed dares it, as the
// first move through would, and looks again. Seasons logged about one
// "walled in" a season so, each out in 3 turns.
func Boxed(w *world.World) bool {
	if w.Here == 0 {
		return false
	}
	for range staleWalls {
		if !boxed(w) {
			return false
		}
		n := wall(w)
		if w.Guards[n].Count > 0 || w.Deadly(n) {
			return true
		}
		w.Dare(n)
	}
	return boxed(w)
}

// staleWalls is the most stale walls Boxed dares at a time.
const staleWalls = 4

// boxed is Boxed without daring stale walls.
func boxed(w *world.World) bool {
	reach := w.Reach(w.Here)
	if d := w.StarDock(); d != 0 && !w.Unsafe(d) {
		if _, ok := reach[d]; ok {
			return false
		}
	} else {
		if len(reach) >= boxedReach {
			return false
		}
		for s := range reach { // any order: the answer is the same
			if !w.Seen(s) {
				return false
			}
		}
	}
	return wall(w) != 0
}

// wall is the sector to break out through: of the unsafe sectors next
// to those in reach, not mined (mines can't be paid or fought) and not
// one the ship was destroyed in (world.Deaths), the one
// that opens the way to the StarDock, then the fewest guards seen, then
// the most sectors opened, then the lowest number. 0 if none.
func wall(w *world.World) int {
	reach := w.Reach(w.Here)
	in := make([]int, 0, len(reach))
	for s := range reach {
		in = append(in, s)
	}
	slices.Sort(in)
	type cand struct {
		s, guards, opened int
		dock              bool
	}
	var best *cand
	seen := map[int]bool{}
	dock := w.StarDock()
	for _, s := range in {
		for _, n := range warpsOf(w, s) {
			if _, died := w.Deaths[n]; seen[n] || !w.Unsafe(n) || w.Mined(n) || died {
				continue
			}
			seen[n] = true
			was := w.Dared[n]
			w.Dare(n)
			more := w.Reach(w.Here)
			w.Dared[n] = was
			_, d := more[dock]
			c := cand{s: n, guards: w.Guards[n].Count, opened: len(more) - len(reach), dock: dock != 0 && d}
			if c.opened <= 0 {
				continue
			}
			if best == nil || c.dock && !best.dock ||
				c.dock == best.dock && (c.guards < best.guards ||
					c.guards == best.guards && (c.opened > best.opened || c.opened == best.opened && c.s < best.s)) {
				best = &c
			}
		}
	}
	if best == nil {
		return 0
	}
	return best.s
}

// breakout dares the wall and moves through it a sector at a time
// (the game's plotter avoids it too), toward the StarDock when the
// wall opens the way. A pod keeps going to the StarDock, for a new
// ship; a ship is done once out of the box and back to its day. At
// the wall's fighters the reflexes call force first.
type breakout struct {
	wall, target, tries int
	box                 map[int]int // where it could reach, walled in
	fund                agent.Goal  // drawing the wall's toll from a treasury first
}

func (*breakout) Name() string { return "breakout" }

func (b *breakout) Step(ctx context.Context, r *agent.Rival) (agent.Status, error) {
	w := r.W
	if b.box == nil {
		b.box = w.Reach(w.Here)
		if b.wall = wall(w); b.wall == 0 {
			return agent.Done, nil // Boxed said there was one
		}
		if !w.InPod() && !beatable(w, w.Guards[b.wall]) {
			// Each retreat costs shields, and a ship out of them is
			// destroyed retreating (seen: a baron lost two ships in
			// two days so): walled in, but not at that price.
			r.Logf("breakout: walled in at %d, but %d's %d guards are more than it can pay or fight",
				w.Here, b.wall, w.Guards[b.wall].Count)
			return agent.Done, nil
		}
		if toll := wallToll(w, w.Guards[b.wall]); toll > 0 && w.Credits() < toll {
			if pl := goals.TollFund(w, toll); pl != nil {
				b.fund = &goals.Fund{Need: max(toll*fundTolls, fundLeast), Planet: pl}
			}
		}
		w.Dare(b.wall)
		b.target = b.wall
		if d := w.StarDock(); d != 0 && !w.Unsafe(d) {
			if _, ok := w.Reach(w.Here)[d]; ok && w.InPod() {
				b.target = d
			}
		}
		r.Logf("breakout: walled in at %d (%d sectors in reach): through %d (%d guards seen) to %d",
			w.Here, len(b.box), b.wall, w.Guards[b.wall].Count, b.target)
	}
	if b.fund != nil {
		st, err := b.fund.Step(ctx, r)
		if st == agent.Done {
			b.fund = nil
		}
		return agent.Running, err
	}
	_, inside := b.box[w.Here]
	switch {
	case r.D.Exited():
		return agent.Done, nil // the pod was destroyed: a new ship tomorrow
	case w.Here == b.target, !inside && !w.InPod():
		r.Logf("breakout: out, in %d", w.Here)
		return agent.Done, nil
	case b.tries >= b.most(w):
		r.Logf("breakout: still walled in at %d after %d tries", w.Here, b.tries)
		return agent.Done, nil
	}
	p := w.Path(func(n int) bool { return n == b.target })
	if len(p) == 0 {
		return agent.Done, nil
	}
	if p[0] == b.wall {
		b.tries++
	}
	_, err := r.Do(ctx, "move", map[string]any{"sector": p[0]})
	return agent.Running, err
}

// beatable says whether a ship can get past the guards seen in the
// wall as force would: a toll paid from the credits aboard, or the
// guards fought by breakNeed. Guards never seen get one look, and
// guards of a mode not seen may be a toll: 1.03d's sector display
// doesn't show the mode, only the encounter does (seasons had a rival
// with 176,852 aboard give up at 55 toll fighters it took for guards).
func beatable(w *world.World, g world.Guard) bool {
	if g.Count == 0 {
		return true
	}
	if toll := wallToll(w, g); toll > 0 && (w.Credits() >= toll || goals.TollFund(w, toll) != nil) {
		return true
	}
	return breakNeed(w, g.Count) <= w.Fighters()
}

// breakNeed is the fighters a walled-in ship fights guards with. A
// toll stack costs about guards / the ship's offensive odds fighters
// to destroy (breach.go stackWorthFighting; single fights up to about
// 1.5 times that), so it takes 1.5 / odds a guard, at least 1.3, and
// never more than breakMargin: a Merchant Freighter (0.8) 1.9 a
// guard, a StarMaster (1.4) 1.3. With 2.2, a Freighter with 106
// fighters sat walled in 12 days behind 55 guards (v2, December 2026).
func breakNeed(w *world.World, guards int) int {
	odds := 1.0
	if c, ok := goals.CurrentShip(w); ok && c.OffensiveOdds > 0 {
		odds = c.OffensiveOdds
	}
	per := min(float64(breakMargin)/10, max(1.3, 1.5/odds))
	return int(float64(guards)*per + 0.5)
}

// wallToll is the toll guards seen in a wall may ask, 0 if they are
// not (or not maybe) toll fighters.
func wallToll(w *world.World, g world.Guard) int64 {
	if g.Mode != "toll" && g.Mode != "" {
		return 0
	}
	return int64(g.Count * world.TollPerFighter)
}

// A treasury draw for a wall takes fundTolls times its toll, at least
// fundLeast: the realm beyond has more tolls on the way to the
// StarDock and the bank.
const (
	fundTolls = 10
	fundLeast = 10000
)

// most is the tries at the wall: a ship stops before retreating costs
// it its shields, a pod has nothing left to lose but the pod.
func (b *breakout) most(w *world.World) int {
	if w.InPod() {
		return 12
	}
	return 2
}

// force answers the wall's fighters when the rival can get past them:
// the toll paid from the credits aboard, or the guards fought with
// every fighter it has if they beat the guards by breakNeed.
// What's left (a hail, too little of either) is settle's.
func (b *breakout) force(ctx context.Context, r *agent.Rival) {
	w, e := r.W, r.W.Encounter
	if e == nil || e.Kind != "" || e.Fighters == nil {
		return
	}
	sector := w.Here
	if e.Sector != nil {
		sector = *e.Sector
	}
	guards := *e.Fighters
	toll := guards * 5 // 1.03d's toll, before the game names it (breach.go)
	if e.Toll != nil {
		toll = *e.Toll
	}
	if e.Mode == "toll" && w.Credits() >= int64(toll) {
		if _, err := r.Do(ctx, "pay_toll", nil); err == nil {
			r.Logf("breakout: paid %d's toll of %d in %d", guards, toll, sector)
			return
		}
	}
	if w.Mined(sector) || w.InPod() || breakNeed(w, guards) > w.Fighters() {
		return
	}
	r.Logf("breakout: fighting %d guards in %d with all %d fighters", guards, sector, w.Fighters())
	for i := 0; i < knobs.K.HuntRounds && atEncounter(r); i++ {
		if _, err := r.Do(ctx, "attack", map[string]any{"fighters": "max"}); err != nil {
			r.Logf("breakout: %v", err)
			return
		}
	}
}

// warpsOf is a sector's warps out, as world's Path follows them: as
// displayed, or as probes were seen to take.
func warpsOf(w *world.World, s int) []int {
	if sec := w.Sectors[s]; sec != nil && len(sec.Warps) > 0 {
		return sec.Warps
	}
	return w.Links[s]
}
