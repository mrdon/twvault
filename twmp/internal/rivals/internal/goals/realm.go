package goals

import (
	"context"
	"slices"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/knobs"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
)

// A rival whose ambition is area of control (victories.md) builds a
// realm: its own fighters left in sector after sector. It trades as a
// merchant does to pay for them, buys them in bulk on its shopping
// trips (realmShopping, from Shopping), carries them in a ship that
// holds a trip's worth (realmShip, from worth) and drops them on the
// way back to its pair and around it (Claim). What it costs, measured
// in 1.03d (December 2026):
//
//   - fighters are sold only at class 0 ports (about 166 credits each
//     at Sol, whatever the quantity; the StarDock sells none), a turn
//     to dock;
//   - deploying costs no turns, and fighters left outside FedSpace and
//     off the space lanes stay night after night; so a realm costs
//     credits and the moves between its sectors, a turn a hop;
//   - deployed fighters are not taxed at login (credits aboard are, 10%
//     from 50,000), so money spent on a realm is never lost to the tax;
//   - toll fighters stop a ship until it pays 5 credits a fighter; the
//     tolls pile up in the sector until the owner drops or takes
//     fighters there (collect.go), and rivals pay a toll they can
//     easily afford when no short detour avoids it (world/tolls.go);
//     defensive ones stop it until it fights or
//     retreats; offensive ones attack it (50 destroyed a Merchant
//     Cruiser with 28 fighters).

// Warlord says whether the rival builds a realm: it reaches for area
// of control, whatever its preset (some careful traders and barons do
// too). Not a hunter: its fighters are its army, and dropping them in
// sectors would leave it unable to hunt, so for a pirate the ambition
// stays a tilt of its daily focus.
func Warlord(w *world.World, p agent.Persona) bool {
	return w.Ambition == string(agent.AreaOfControl) && !p.Hunts()
}

// holdFighters is the fighters the rival leaves in each sector of its
// realm: knobs.K.ClaimFighters, more for a defender, never fewer than
// stop anyone (minGuards).
func holdFighters(p agent.Persona) int {
	return max(minGuards, knobs.K.ClaimFighters, agent.Scale(knobs.K.ClaimFighters, p.Defend))
}

// claimMode is how its realm's fighters treat others, by Boldness: the
// mildest a rival's nerve allows. Toll fighters let every trader pass
// for a fee, so a realm doesn't wall the universe off; a bold rival's
// stop ships (defensive). None attack (offensive): 50 destroy a new
// trader's ship, and the realm would be a minefield for every pod.
func claimMode(p agent.Persona) string {
	if p.Boldness >= 7 {
		return "defensive"
	}
	return "toll"
}

// claimShare is the percent of spare credits a warlord spends on its
// realm at a shop: knobs.K.ClaimShare, less for a hoarder.
func claimShare(p agent.Persona) int { return agent.Scale(knobs.K.ClaimShare, 10-p.Hoard) }

// claimTrip is the fighters worth a trip: knobs.K.ClaimTrip sectors'.
func claimTrip(p agent.Persona) int { return holdFighters(p) * knobs.K.ClaimTrip }

// claimSpare is the fighters aboard the realm can have: all but what
// the rival keeps against a threat (DefenceFighters).
func claimSpare(w *world.World, p agent.Persona) int {
	keep := 0
	if lim := w.Status.ShipLimits; lim != nil {
		keep = DefenceFighters(w, p, lim.Fighters)
	}
	return max(0, w.Fighters()-keep)
}

// claimable says whether the rival may claim sector s: outside
// FedSpace (the Federation shoots fighters down there), off the space
// lanes (the night clears them), not the StarDock's, not where others'
// mines or fighters are, not a class 0 port's (a lane in all but name),
// and not a beacon or a sector it was refused.
func claimable(w *world.World, s int) bool {
	if s <= 0 || w.FedSpace(s) || s == w.StarDock() || w.Lane(s) || w.Unsafe(s) || w.Mined(s) ||
		w.Realm.Barred[s] || w.Beacon(s) > 0 {
		return false
	}
	if sec := w.Sectors[s]; sec != nil && (sec.Port != nil && sec.Port.Class == 0 || hostileFighters(sec)) {
		return false
	}
	return true
}

func hostileFighters(sec *events.Sector) bool {
	f := sec.Fighters
	return f != nil && f.Count > 0 && f.Owner != "yours"
}

// claimNeed is the fighters sector s needs to be held: all of them if
// it isn't, the shortfall if it lost some.
func claimNeed(w *world.World, p agent.Persona, s int) int {
	return max(0, holdFighters(p)-w.Claimed(s))
}

// realmHome is where the realm grows: around the pair the rival works,
// which it comes back to after every errand, so claims cost few extra
// moves; with no pair, where it last claimed.
func realmHome(w *world.World) int {
	switch {
	case w.LastPair != nil:
		return w.LastPair.Buy
	case w.Realm.Home != 0:
		return w.Realm.Home
	}
	return w.Here
}

// nextClaim is the sector to claim next and the moves to it: of the
// sectors that need fighters, the one nearest the way from the ship to
// its home and then around it (moves from here plus moves from home),
// so a trip from the shop claims along the way back. A sector in a
// bubble counts Defend/4 moves nearer: nobody passes through it, so
// nobody breaks it. Ties go to the lower sector. 0 for none.
func nextClaim(w *world.World, p agent.Persona, skip map[int]bool) (int, int) {
	here, home := w.Reach(w.Here), w.Reach(realmHome(w))
	bubble := map[int]bool{}
	for _, s := range w.BubbleSectors() {
		bubble[s] = true
	}
	best, cost, moves := 0, 0, 0
	for _, s := range sortedInts(here) {
		dh, ok := home[s]
		if !ok || skip[s] || !claimable(w, s) || claimNeed(w, p, s) == 0 {
			continue
		}
		c := here[s] + dh
		if bubble[s] {
			c -= p.Defend / 4
		}
		if best == 0 || c < cost {
			best, cost, moves = s, c, here[s]
		}
	}
	return best, moves
}

func sortedInts(m map[int]int) []int {
	out := make([]int, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// claimReserve is the turns a claim trip leaves for the day's end: the
// bank, or parking, and knobs.K.ClaimTurns more.
func claimReserve(w *world.World) int {
	r := knobs.K.ClaimTurns
	if d := w.StarDock(); d != 0 {
		r += turnsTo(w, d)
	}
	return r
}

// WantClaim says whether to go and claim sectors now: a warlord with a
// trip's worth of fighters to spare (or a full ship), the turns for it,
// and somewhere to put them.
func WantClaim(r *agent.Rival) bool {
	w, p := r.W, r.P
	if !Warlord(w, p) || w.InPod() || w.Status.ShipLimits == nil || w.Turns() <= claimReserve(w) {
		return false
	}
	spare, hold := claimSpare(w, p), holdFighters(p)
	full := w.Status.ShipLimits.Fighters-w.Fighters() < hold
	if spare < hold || spare < claimTrip(p) && !full {
		return false
	}
	s, _ := nextClaim(w, p, nil)
	return s != 0
}

// Claim drops the fighters the rival can spare in the sectors nextClaim
// picks, a hop at a time, so it claims each sector it passes that
// needs it, until they run short, the turns come down to the reserve,
// or no sector is left to claim.
type Claim struct {
	claimed int
	skip    map[int]bool
}

func (*Claim) Name() string { return "claim" }

func (g *Claim) Step(ctx context.Context, r *agent.Rival) (agent.Status, error) {
	w, p := r.W, r.P
	if route, ok := w.NextLaneRoute(); ok {
		// Fighters on a lane die each night: chart them first (the
		// plotter costs no turns).
		return agent.Running, chartLane(ctx, r, route)
	}
	hold := holdFighters(p)
	if n := claimNeed(w, p, w.Here); n > 0 && claimable(w, w.Here) && claimSpare(w, p) >= n && !g.skip[w.Here] {
		return agent.Running, g.deploy(ctx, r, hold) // collects any tolls there too
	}
	if ok, err := collectHere(ctx, r); ok { // passing a sector of its own
		return agent.Running, err
	}
	target, moves := nextClaim(w, p, g.skip)
	if target == 0 || claimSpare(w, p) < claimNeed(w, p, target) || w.Turns()-moves <= claimReserve(w) {
		r.Logf("realm: %d claimed this trip; %d sectors, %d fighters; %d aboard, %d turns left",
			g.claimed, len(w.Claims()), w.RealmFighters(), w.Fighters(), w.Turns())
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

// skipSector leaves a sector there is no way to today.
func (g *Claim) skipSector(s int) {
	if g.skip == nil {
		g.skip = map[int]bool{}
	}
	g.skip[s] = true
}

// deploy leaves hold fighters in the ship's sector (a deploy sets the
// sector's total) in the persona's mode.
func (g *Claim) deploy(ctx context.Context, r *agent.Rival, hold int) error {
	w, s := r.W, r.W.Here
	pile, before := w.Uncollected(s), w.Credits()
	d, err := r.Do(ctx, "deploy", map[string]any{"item": "fighters", "count": hold, "mode": claimMode(r.P)})
	if d != nil && d.OK {
		if pile > 0 {
			r.Logf("realm: collected %d in tolls in %d (listed %d)", w.Credits()-before, s, pile)
		}
		w.Claim(s, hold)
		w.Realm.Home = realmHome(w)
		g.claimed++
		return nil
	}
	if d != nil {
		// FedSpace it didn't know, or the game said no: never again.
		r.Logf("realm: no claim in %d: %s", s, d.Error)
		w.Bar(s)
	}
	return ignoreFailed(err)
}

// WantSurvey says whether to list the realm's fighters: once a day,
// before claiming, as the listing (free) is how the rival learns which
// sectors lost theirs while it was away.
func WantSurvey(w *world.World, p agent.Persona) bool {
	return Warlord(w, p) && len(w.Claims()) > 0 && w.Realm.Listed != w.Date.Format("2006-01-02")
}

// Survey lists the rival's deployed fighters.
type Survey struct{}

func (*Survey) Name() string { return "survey" }

func (*Survey) Step(ctx context.Context, r *agent.Rival) (agent.Status, error) {
	w := r.W
	before := w.RealmFighters()
	if _, err := r.Do(ctx, "deployed", nil); err != nil {
		w.Realm.Listed = w.Date.Format("2006-01-02") // not again today
		return agent.Done, ignoreFailed(err)
	}
	short := 0
	for _, s := range w.Claims() {
		if claimNeed(w, r.P, s) > 0 {
			short++
		}
	}
	r.Logf("realm: %d sectors, %d fighters (%d believed), %d short", len(w.Claims()), w.RealmFighters(), before, short)
	return agent.Done, nil
}

// realmShopping is a warlord's shopping once the holds are full and its
// ship is the one it wants: a share of spare credits (claimShare) on
// fighters for the realm, as many as the ship carries, when that makes
// a trip's worth (or fills the ship) and there is somewhere to put them.
func realmShopping(w *world.World, p agent.Persona, out map[string]int, spare int64, price func(string) int64) map[string]int {
	lim := w.Status.ShipLimits
	room := lim.Fighters - w.Fighters() - out["fighters"]
	n := int(min(int64(room), spare*int64(claimShare(p))/100/price("fighters")))
	if n < holdFighters(p) || n < min(claimTrip(p), room) {
		return out
	}
	if s, _ := nextClaim(w, p, nil); s == 0 && w.Fighters() >= claimTrip(p) {
		return out // nowhere known to put more
	}
	out["fighters"] += n
	return out
}

// realmShip marks down, for a warlord, a ship that can't carry a trip's
// fighters, in proportion: a Freighter's 300 would make a trip to the
// shop for every five sectors, so it flies a ship that holds thousands.
func realmShip(w *world.World, p agent.Persona, s events.ShipSpec, sc int) int {
	if want := claimTrip(p); Warlord(w, p) && s.MaxFighters < want {
		return sc * s.MaxFighters / want
	}
	return sc
}
