package goals

import (
	"context"

	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/knobs"
)

// A warlord's tolls pile up in its sectors (world/tolls.go): nobody
// hands them over, and they reach its credits only when it drops or
// takes fighters in the sector, for no turns. So it collects:
//
//   - wherever it stands in one of its sectors with tolls in it: on a
//     claim trip (Claim) or a trip of its own (Collect);
//   - on a trip of its own when its listing (Survey, the day's first
//     errand) shows a pile worth the moves: at least knobs.K.CollectMin,
//     and more than trading would make in the moves there and back
//     (agent.Rival.TurnWorth a move). Each leg goes to the pile paying
//     most a move, so piles near each other are taken in one trip.

// collectWorth is how much the pile in sector s is worth going for,
// moves away: credits a move, 0 when not worth the trip.
func collectWorth(r *agent.Rival, s, moves int) int {
	pile := r.W.Uncollected(s)
	if pile < knobs.K.CollectMin || r.W.Claimed(s) == 0 || pile < 2*moves*r.TurnWorth() {
		return 0
	}
	return pile / max(1, moves)
}

// nextCollect is the sector to collect at next and the moves to it: of
// the piles worth the trip, the one paying most a move (ties to the
// lower sector). 0 for none.
func nextCollect(r *agent.Rival, skip map[int]bool) (int, int) {
	here := r.W.Reach(r.W.Here)
	best, worth, moves := 0, 0, 0
	for _, s := range r.W.TollSectors() {
		d, ok := here[s]
		if !ok || skip[s] {
			continue
		}
		if v := collectWorth(r, s, d); v > worth {
			best, worth, moves = s, v, d
		}
	}
	return best, moves
}

// WantCollect says whether to go and collect tolls now: a warlord with
// the turns for it and a pile worth the trip.
func WantCollect(r *agent.Rival) bool {
	w := r.W
	if !Warlord(w, r.P) || w.InPod() || w.Turns() <= claimReserve(w) {
		return false
	}
	s, _ := nextCollect(r, nil)
	return s != 0
}

// collectHere collects the tolls in the ship's sector, if it holds it
// and there are any: it drops the fighters already there again (a
// deploy sets the sector's total), so nothing else changes.
func collectHere(ctx context.Context, r *agent.Rival) (bool, error) {
	w, s := r.W, r.W.Here
	pile := w.Uncollected(s)
	sec := w.Sectors[s]
	if pile == 0 || sec == nil || sec.Fighters == nil || sec.Fighters.Owner != "yours" || sec.Fighters.Count == 0 {
		return false, nil
	}
	before := w.Credits()
	d, err := r.Do(ctx, "deploy", map[string]any{"item": "fighters", "count": sec.Fighters.Count, "mode": claimMode(r.P)})
	delete(w.Realm.Tolls, s) // collected, or the game said no: not again today
	if d != nil && d.OK {
		r.Logf("realm: collected %d in tolls in %d (listed %d)", w.Credits()-before, s, pile)
		return true, nil
	}
	return true, ignoreFailed(err)
}

// Collect goes from pile to pile of tolls worth the trip, collecting
// each, and any it passes, until none is left worth it or the turns
// come down to the reserve.
type Collect struct {
	skip map[int]bool
}

func (*Collect) Name() string { return "collect" }

func (g *Collect) Step(ctx context.Context, r *agent.Rival) (agent.Status, error) {
	w := r.W
	if ok, err := collectHere(ctx, r); ok {
		return agent.Running, err
	}
	target, moves := nextCollect(r, g.skip)
	if target == 0 || w.Turns()-moves <= claimReserve(w) {
		return agent.Done, nil
	}
	path := w.Path(func(s int) bool { return s == target })
	if len(path) == 0 {
		g.skipSector(target)
		return agent.Running, nil
	}
	_, err := r.Do(ctx, "move", map[string]any{"sector": path[0]})
	if agent.NoRoute(err) || unsafe(err) {
		g.skipSector(target)
		return agent.Running, nil
	}
	return agent.Running, err
}

func (g *Collect) skipSector(s int) {
	if g.skip == nil {
		g.skip = map[int]bool{}
	}
	g.skip[s] = true
}
