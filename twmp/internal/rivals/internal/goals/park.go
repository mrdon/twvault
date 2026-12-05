package goals

import (
	"context"
	"fmt"

	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/knobs"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
)

// A careful trader answers a threat (world.Menace) in three ways, each
// scaled by its Caution and none taken while no one threatens it:
//
//   - it carries fighters against what the threat was seen with
//     (DefenceFighters), even while saving for a ship;
//   - it prefers a ship that can carry them (worth, ships.go);
//   - at the day's end it parks out of the way and leaves its fighters
//     guarding the ship (Park), and takes them back in the morning
//     (Unpark). Guards fight about 2:1 where the ship's own fighters
//     fight 1:1, and hunters treat a guarded sector as danger.

// minGuards is the fewest fighters worth leaving on guard: fewer stop
// no hunter, yet block a lane for every escape pod, and stay for good
// if the ship is lost overnight and never comes back for them.
const minGuards = 50

// turnsPerHop is the turns a move to the parking spot is taken to
// cost: a warp and the sector display, in the ships merchants fly.
const turnsPerHop = 2

// DefenceFighters is the fighters the rival wants aboard against the
// threat: Caution tenths of what the threat could bring (guards fight
// about 2:1, so half of it holds a parked ship), or, carrying a lot
// and hunted, an army (richFighters, cloak.go), as far as maxFighters
// goes. 0 when nothing threatens it.
func DefenceFighters(w *world.World, p agent.Persona, maxFighters int) int {
	m, _ := menace(w, p)
	return min(maxFighters, max(m*p.Caution()/10, richFighters(w, p)))
}

// menace is the threat as this rival sees it (world.Menace): only a
// rival of knobs.K.WaryFrom Caution or more fears armed strangers;
// others wait for a deed (an attack on them, a kill in the news).
func menace(w *world.World, p agent.Persona) (int, string) {
	return w.Menace(p.Caution() >= knobs.K.WaryFrom)
}

// parkHops is how far the rival goes to park: the more careful, the
// further from its pair it is willing to go.
func parkHops(p agent.Persona) int { return p.Caution() / 2 }

// Wary says whether the rival should end today parked: it hasn't
// parked yet, and it has a cloak to sleep in tonight (cloak.go, any
// persona), or it is careful at all and threatened, or the day's focus
// is defending (the Strategist chose it for an old grudge or the
// credits aboard): a guarded night out of the way is what a defend day
// buys.
func Wary(r *agent.Rival) bool {
	if r.W.Parked || r.W.InPod() {
		return false
	}
	if CloakTonight(r.W, r.P) {
		return true
	}
	if r.P.Caution() <= 0 {
		return false
	}
	m, _ := menace(r.W, r.P)
	return m > 0 || r.Focus == agent.Defend
}

// WantPark says whether to park for the night now: the rival is Wary
// and its turns are down to the trip to a parking spot.
func WantPark(r *agent.Rival) bool {
	w := r.W
	return w.Turns() >= 0 && w.Turns() <= parkHops(r.P)*turnsPerHop+knobs.K.ParkSlack && Wary(r) &&
		Bed(w, r.P) == nil // a citadel in reach beats parking (remain.go)
}

// Park charts the space lanes it can (hide.go), picks a hiding place
// near by by the night's style (world.ParkSpotStyled), checks a bubble
// or corridor for a back door the first time, moves there, and then
// sleeps cloaked, or leaves guards. It ends the day.
type Park struct {
	spot            int
	style           world.ParkStyle
	chosen, retried bool
	tested          bool
}

func (*Park) Name() string { return "park" }

func (g *Park) Step(ctx context.Context, r *agent.Rival) (agent.Status, error) {
	w := r.W
	if route, ok := w.NextLaneRoute(); ok {
		return agent.Running, chartLane(ctx, r, route)
	}
	if !g.chosen {
		g.chosen = true
		hops := min(parkHops(r.P), max(0, (w.Turns()-4)/turnsPerHop))
		g.style = parkStyle(r)
		spot, path := w.ParkSpotStyled(hops, g.style)
		if spot == 0 {
			spot = w.Here
		}
		g.spot = spot
		_, why := menace(w, r.P)
		switch {
		case CloakTonight(w, r.P):
			why = fmt.Sprintf("%d credits aboard (cloaking; hunter: %q)", AtRisk(w), why)
		case why == "":
			why = "nobody (a defend day)"
		}
		r.Logf("park: wary of %s: parking in %d (%s), %d moves (%d turns left, %d hops allowed)", why, spot, styleName(g.style), len(path), w.Turns(), hops)
	}
	if !g.tested {
		g.tested = true
		if ok, err := backdoorTest(ctx, r, g.spot); !ok {
			g.chosen = false // a back door: choose again, without it
			return agent.Running, err
		}
	}
	if w.Here != g.spot {
		_, err := r.Do(ctx, "move", map[string]any{"sector": g.spot})
		if err != nil {
			g.spot = w.Here // stopped on the way: park where it is
		}
		return agent.Running, err
	}
	if !g.retried && w.ShipsHere() {
		// Someone is in the spot (or was in the one it settled for):
		// guards wouldn't stop a ship already inside. Look once more
		// from here with the turns left.
		g.retried, g.chosen, g.tested = true, false, false
		r.Logf("park: someone is in %d: looking again", w.Here)
		return agent.Running, nil
	}
	w.Parked = true
	if CloakTonight(w, r.P) {
		// Hidden completely: guards would only show someone is here.
		w.Cloaked = true
		w.ParkedAt, w.ParkedWith = w.Here, 0
		r.Logf("park: sleeping cloaked in %d", w.Here)
		return agent.Done, nil
	}
	n := guardsToLeave(r)
	if b := w.Beacon(w.Here); n > 0 && b > 0 {
		n += b // deploy sets the sector's total: the beacon stays out
	}
	if n == 0 || w.InPod() || w.FedSpace(w.Here) || w.Here == w.StarDock() || w.Lane(w.Here) {
		r.Logf("park: in %d, no guards (%d fighters aboard)", w.Here, w.Fighters())
		return agent.Done, nil
	}
	if _, err := r.Do(ctx, "deploy", map[string]any{"item": "fighters", "count": n}); err != nil {
		r.Logf("park: deploy: %v", err)
		return agent.Done, nil // the ship still rests out of the way
	}
	w.ParkedAt, w.ParkedWith = w.Here, n
	r.Logf("park: %d fighters guard the ship in %d, %d aboard", n, w.Here, w.Fighters())
	return agent.Done, nil
}

// WantUnpark says whether the rival left guards with its ship last
// night and is still there to take them back.
func WantUnpark(w *world.World) bool { return w.ParkedAt != 0 }

// Unpark takes back the fighters guarding the ship before it leaves.
// A ship towed away or destroyed overnight has no guards to recall.
type Unpark struct{}

func (*Unpark) Name() string { return "unpark" }

func (*Unpark) Step(ctx context.Context, r *agent.Rival) (agent.Status, error) {
	w := r.W
	at := w.ParkedAt
	w.ParkedAt = 0
	if w.InPod() {
		// Found where it hid: in a bubble, there is a way in it
		// didn't know of (or the hunter came through the entrance);
		// either way, not trusted again.
		w.MarkBackdoor(at)
	}
	if w.Here != at || w.InPod() || w.ParkedWith == 0 {
		if w.ParkedWith > 0 {
			r.Logf("unpark: the ship is in %d, not %d: guards left behind", w.Here, at)
		}
		return agent.Done, nil
	}
	before := w.Fighters()
	// A TransWarp beacon parked beside stays (transwarp.go).
	if _, err := r.Do(ctx, "deploy", map[string]any{"item": "fighters", "count": w.Beacon(at)}); err != nil {
		r.Logf("unpark: recall: %v", err)
		return agent.Done, nil
	}
	_, err := r.Do(ctx, "info", nil)
	got := w.Fighters() - before
	r.Logf("unpark: recalled %d fighters from %d", got, at)
	if w.LaneLost > 0 {
		// Should not happen: lanes are charted before parking. The
		// Federation's mail named the sector, so it is a lane now.
		r.Logf("unpark: the Federation destroyed %d guards in %d, a space lane", w.LaneLost, at)
	}
	return agent.Done, err
}
