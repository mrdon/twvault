package goals

import (
	"context"
	"fmt"

	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/knobs"
	"github.com/mrdon/twvault/twmp/internal/rivals/world"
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

// A planet below citadel level 2 (bedLevel, remain.go) has no fighters
// to stop a lander, and pirates and warlords empty or claim such
// planets overnight. In 1.03d no one lands on a planet while its
// owner's ship is in the sector, so a Wary rival with one parks beside
// it for the night (Watch), where that is safe. Unthreatened, it
// doesn't: three merchants alone lost 15% of their money to mornings
// spent coming back from their planets.

// A ship that ends its day out of turns stays where it stopped, often
// in a space lane or on its pair, where a hunter's sector displays,
// holo scans and probes find it. Round 4's mixed seasons: 10 of the
// pirate's 17 kills were ships out of turns in space, 1.65M of its
// 1.73M ship loot, mostly days 5-7 and before the victim had seen any
// deed (a merchant with 0.7M aboard in a lane, before its level 1).
// So at a crowded table, or with an evil trader in the rankings, a
// veteran keeps the turns to park out of the way every night from
// the second day (hostileTable), deed or no deed; and with a lot
// aboard it parks where it is hardest to find (Park).

// hostileTable is why the table itself is reason enough to park
// tonight, "" if it isn't: an evil trader in the rankings (read daily
// for no turns, trade.go), or from the second day knobs.K.ParkTable
// traders or more listed. Unlisted, a rival knows only what it saw.
func hostileTable(w *world.World) string {
	if n := w.ListedEvil(); n != "" {
		return n + " (evil in the rankings)"
	}
	if t := knobs.K.ParkTable; t > 0 {
		if n, later := w.Table(); later && n+1 >= t {
			return fmt.Sprintf("a table of %d", n+1)
		}
	}
	return ""
}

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
// and hunted, an army (richFighters, cloak.go), or a threatened
// warlord's night guards (RealmReserve, realmsafe.go), as far as
// maxFighters goes. 0 when nothing threatens it.
func DefenceFighters(w *world.World, p agent.Persona, maxFighters int) int {
	m, _ := menace(w, p)
	want := max(m*p.Caution()/10, richFighters(w, p), RealmReserve(w, p))
	if p.Caution() > 0 && hostileTable(w) != "" {
		// Parked every night at a crowded table, but with nothing to
		// leave on guard: in a 7-day game all three rivals slept with 0
		// fighters, where a probe or a holo scan found them and a
		// player killed each with the fighters he had.
		want = max(want, knobs.K.TableFighters)
	}
	return min(maxFighters, want)
}

// menace is the threat as this rival sees it (world.Menace): only a
// rival of knobs.K.WaryFrom Caution or more fears armed strangers;
// others wait for a deed (an attack on them, a kill in the news). With
// knobs.K.CloakAboard or more aboard, a trader known to raid
// (world.KnownRaider: evil in the rankings) is a threat too: round 3's
// merchant+pirate seasons had merchants keep their money aboard because
// the pirate was evil in the rankings (vaultsafe.go), and then end the
// day uncloaked, where the pirate found 0.83M and 1.69M aboard.
func menace(w *world.World, p agent.Persona) (int, string) {
	m, why := w.Menace(p.Caution() >= knobs.K.WaryFrom)
	if AtRisk(w) >= int64(knobs.K.CloakAboard) {
		if n, f := w.KnownRaider(); n != "" && f > m {
			m, why = f, fmt.Sprintf("%s (known to raid; %d credits aboard)", n, AtRisk(w))
		}
	}
	return m, why
}

// parkHops is how far the rival goes to park: at least
// knobs.K.ParkHops, the more careful the further, and a hop more for
// each knobs.K.ParkHopCredits aboard. Caution/2 alone (1 for a raider,
// 2 for a merchant) left only the corridor or bubble beside its pair,
// where a probe sent along the pair's course or a holo scan from its
// port found it: a 7-day game's rivals died there, never in a dead end.
func parkHops(w *world.World, p agent.Persona) int {
	n := max(knobs.K.ParkHops, p.Caution()/2)
	if per := knobs.K.ParkHopCredits; per > 0 {
		n += int(AtRisk(w) / int64(per))
	}
	return min(n, max(knobs.K.ParkHopsMax, p.Caution()/2))
}

// Wary says whether the rival should end today parked: it hasn't
// parked yet, and it has a cloak to sleep in tonight (cloak.go, any
// persona), or it is careful at all and threatened, or its table is
// hostile (hostileTable; hunters excepted: they are what it fears),
// or the day's focus is defending (the Strategist chose it for an old
// grudge or the credits aboard): a guarded night out of the way is
// what a defend day buys.
func Wary(r *agent.Rival) bool {
	if r.W.Parked || r.W.InPod() {
		return false
	}
	if CloakTonight(r.W, r.P) || r.W.NoCloaks && Rich(r.W, r.P) {
		// Rich with no cloak (the game's rivals don't cloak): it hides
		// instead, whatever its temper.
		return true
	}
	if r.P.Caution() <= 0 {
		return false
	}
	if !r.P.Hunts() && hostileTable(r.W) != "" {
		return true
	}
	m, _ := menace(r.W, r.P)
	return m > 0 || r.Focus == agent.Defend || RealmWary(r.W, r.P)
}

// WantPark says whether to park for the night now: the rival is Wary
// and its turns are down to the trip to a parking spot, or to its
// planet's sector.
func WantPark(r *agent.Rival) bool {
	w := r.W
	trip := parkHops(w, r.P) * turnsPerHop
	if pl := watching(r); pl != nil {
		trip = max(trip, turnsTo(w, pl.Sector))
	}
	if b := RealmBed(w, r.P); b != 0 {
		trip = max(trip, turnsTo(w, b)) // realmsafe.go
	}
	trip += guardTrip(w, r.P)
	return w.Turns() >= 0 && w.Turns() <= trip+knobs.K.ParkSlack && Wary(r) &&
		Bed(w, r.P) == nil // a citadel in reach beats parking (remain.go)
}

// Strands says whether a trip to sector to would leave the rival, Wary
// with no citadel in reach, short of the turns to park after it: a
// trade move is one action however far, and a merchant that stashed
// with 30 turns left set off for a pair 13 moves away and ended the
// day out of turns on the way (round 4 fix seasons, mixed seed 19).
func Strands(r *agent.Rival, to int) bool {
	w := r.W
	if w.Turns() < 0 || to == w.Here || !Wary(r) || Bed(w, r.P) != nil {
		return false
	}
	return w.Turns()-turnsTo(w, to) < parkHops(w, r.P)*turnsPerHop+knobs.K.ParkSlack
}

// Watch is the planet the rival parks beside tonight, nil for none:
// the nearest of its planets below bedLevel, in a sector it doesn't
// keep out of, the trip there in reach of the turns left.
func Watch(w *world.World) *world.Planet {
	if w.InPod() {
		return nil
	}
	var watch *world.Planet
	best := 0
	for _, pl := range w.Estate.Planets {
		if pl.Sector == 0 || w.Now(pl).Citadel >= bedLevel || w.Unsafe(pl.Sector) {
			continue
		}
		if pl.Sector != w.Here && w.Path(func(n int) bool { return n == pl.Sector }) == nil {
			continue
		}
		if t := turnsTo(w, pl.Sector); t <= w.Turns() && (watch == nil || t < best) {
			watch, best = pl, t
		}
	}
	return watch
}

// watching is the planet Park goes to: a cloaked night is hidden
// wherever it is spent, and a cloak keeps a rich hold safe, so a
// cloaking rival parks as before. Nor does a ship without minGuards
// fighters to leave: unguarded beside its planet, where it is seen
// every day, it is where a hunter looks first, and the hunter lands
// after the kill anyway (round 4 fix seasons: 5 of 9 mixed kills,
// barons and warlords with 0 fighters). Nor on a night parked for the
// table alone (hostileTable): no lander is known, and mornings spent
// coming back from the planet cost merchants 15% of their money.
func watching(r *agent.Rival) *world.Planet {
	w := r.W
	if CloakTonight(w, r.P) || w.Fighters() < minGuards || AtRisk(w) >= int64(knobs.K.CloakAboard) {
		return nil // a rich hold outweighs a young planet: it hides
	}
	if RealmBed(w, r.P) != 0 {
		return nil // a warlord sleeps inside its realm (realmsafe.go)
	}
	if m, _ := menace(w, r.P); m == 0 && r.Focus != agent.Defend {
		return nil
	}
	return Watch(w)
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
	watch           bool  // parking beside its own planet
	near            bool  // blocked on the way: a spot near by, not the planet
	shop            *Shop // the evening's trip for guards (guardTrip); nil when done
	shopped         bool
}

func (*Park) Name() string { return "park" }

func (g *Park) Step(ctx context.Context, r *agent.Rival) (agent.Status, error) {
	w := r.W
	if route, ok := w.NextLaneRoute(); ok {
		return agent.Running, chartLane(ctx, r, route)
	}
	if !g.shopped {
		// Guards first: the day's errands come between trading runs, and
		// a merchant that could buy 139 fighters traded on to the last
		// and parked with none.
		g.shopped = true
		if guardTrip(w, r.P) > 0 {
			g.shop = &Shop{}
		}
	}
	if g.shop != nil {
		st, err := g.shop.Step(ctx, r)
		if st == agent.Done || err != nil {
			g.shop = nil
		}
		return agent.Running, err
	}
	if !g.chosen {
		g.chosen = true
		hops := min(parkHops(w, r.P), max(0, (w.Turns()-4)/turnsPerHop))
		if b := RealmBed(w, r.P); b != 0 {
			// Inside its realm, behind its stacks (realmsafe.go).
			g.spot, g.tested, g.retried = b, true, true
			r.Logf("park: in %d, inside the realm (threat %d, reserve %d)", b, realmThreat(w), RealmReserve(w, r.P))
			return agent.Running, nil
		}
		if pl := watching(r); pl != nil && !g.near {
			// No back door to test, and no other spot: the planet is
			// what it guards.
			g.spot, g.watch, g.tested, g.retried = pl.Sector, true, true, true
			r.Logf("park: beside %s in %d (citadel %d): no one lands while its ship is there", pl.Name, pl.Sector, w.Now(pl).Citadel)
			return agent.Running, nil
		}
		if s, n := fedSpot(w); s != 0 && n*turnsPerHop <= w.Turns() {
			// Protected there (FedSafe): no hiding place beats it. Only
			// a ship the Feds protect: a powerful one parked in FedSpace
			// is as open to attack as anywhere.
			g.spot, g.tested, g.retried = s, true, true
			r.Logf("park: in FedSpace, %d (%d moves; alignment %d, experience %d, %d fighters)",
				s, n, w.Alignment(), w.Experience(), w.Fighters())
			return agent.Running, nil
		}
		g.style = parkStyle(r)
		if g.style == world.OffLane && AtRisk(w) >= int64(knobs.K.CloakAboard) {
			// Loot worth a hunter's probes: a bubble's dead end
			// takes the most finding.
			g.style = world.InBubble
		}
		spot, path := w.ParkSpotStyled(hops, g.style)
		if spot == 0 && w.Turns() > hops*turnsPerHop+2 {
			// Nothing out of the way that near: further, as far as
			// the turns go, rather than stay in a lane.
			hops = (w.Turns() - 2) / turnsPerHop
			spot, path = w.ParkSpotStyled(hops, g.style)
		}
		if spot == 0 {
			spot = w.Here
		}
		g.spot = spot
		_, why := menace(w, r.P)
		switch {
		case CloakTonight(w, r.P):
			why = fmt.Sprintf("%d credits aboard (cloaking; hunter: %q)", AtRisk(w), why)
		case why == "" && hostileTable(w) != "":
			why = hostileTable(w)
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
			r.Logf("park: stopped on the way to %d: %v", g.spot, err)
			g.spot = w.Here // stopped on the way: park where it is
			if !g.near && w.Turns() > 0 {
				// Or choose once more, near by: stopped where it
				// couldn't leave guards, a merchant on its way to
				// its planet was followed in by a hunter that saw
				// it warp out, and lost 0.56M.
				g.near, g.chosen, g.tested = true, false, false
			}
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
	stay := 0
	if n > 0 {
		stay = RealmStay(w, w.Here) // so does a claim (realmsafe.go)
		n += stay
	}
	if n == 0 || w.InPod() || w.FedSpace(w.Here) || w.Here == w.StarDock() || w.Lane(w.Here) {
		r.Logf("park: in %d, no guards (%d fighters aboard)", w.Here, w.Fighters())
		return agent.Done, nil
	}
	if _, err := r.Do(ctx, "deploy", map[string]any{"item": "fighters", "count": n}); err != nil {
		r.Logf("park: deploy: %v", err)
		return agent.Done, nil // the ship still rests out of the way
	}
	w.ParkedAt, w.ParkedWith = w.Here, n-stay
	r.Logf("park: %d fighters guard the ship in %d, %d aboard", n-stay, w.Here, w.Fighters())
	return agent.Done, nil
}

// decoyLeft is the fighters (knobs.K.Pickets) left behind in last
// night's spot when the guards are recalled. A player found a 7-day
// game's rivals with a few cheap ether probes. Any fighter kills a
// probe, but one beside the ship, or a line of them on its way in,
// only shows where to look; left behind every morning, they dot the
// places a rival hides, and a probe lost in one says nothing of which
// holds the ship tonight. Not in a space lane, FedSpace or the
// StarDock, nor all the guards there were.
func decoyLeft(w *world.World, at int) int {
	n := knobs.K.Pickets
	if n <= 0 || w.ParkedWith <= n || w.FedSpace(at) || at == w.StarDock() || w.Lane(at) {
		return 0
	}
	return n
}

// guardTrip is the turns to a shop for guards before parking
// (WantGuardShop), 0 for none wanted or none known.
func guardTrip(w *world.World, p agent.Persona) int {
	if !WantGuardShop(w, p) {
		return 0
	}
	shop, path, ok := w.Shop()
	if !ok {
		return 0
	}
	if shop == w.Here {
		return 1
	}
	return len(path)*turnsPerHop + 2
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
	// A TransWarp beacon parked beside stays (transwarp.go), and so
	// does a decoy.
	decoy := decoyLeft(w, at)
	args := map[string]any{"item": "fighters", "count": w.Beacon(at) + RealmStay(w, at) + decoy}
	if m := RealmStayMode(w, r.P, at); m != "" {
		args["mode"] = m // the realm's claim stays, as a toll again
	}
	if _, err := r.Do(ctx, "deploy", args); err != nil {
		r.Logf("unpark: recall: %v", err)
		return agent.Done, nil
	}
	_, err := r.Do(ctx, "info", nil)
	got := w.Fighters() - before
	r.Logf("unpark: recalled %d fighters from %d", got, at)
	if decoy > 0 {
		r.Logf("unpark: %d left in %d as a decoy", decoy, at)
	}
	if w.LaneLost > 0 {
		// Should not happen: lanes are charted before parking. The
		// Federation's mail named the sector, so it is a lane now.
		r.Logf("unpark: the Federation destroyed %d guards in %d, a space lane", w.LaneLost, at)
	}
	return agent.Done, err
}

// FedSafe says whether the Federation protects the rival's ship in
// FedSpace (game_facts.md): alignment 0 or more, experience under
// 1,000 and 50 fighters or fewer. Overnight the Feds tow every ship
// out (the squatter limit, 0 by default), so it keeps the ship safe
// only until the night.
func FedSafe(w *world.World) bool {
	return !w.InPod() && w.Status.Alignment != nil && w.Alignment() >= 0 &&
		w.Status.Experience != nil && w.Experience() < fedExperience && w.Fighters() <= fedFighters
}

// The most experience and fighters a ship the Feds protect may have.
const (
	fedExperience = 1000
	fedFighters   = 50
)

// fedSpot is the nearest FedSpace sector and the moves there, 0 when
// the rival isn't FedSafe or knows no way in.
func fedSpot(w *world.World) (int, int) {
	if !FedSafe(w) {
		return 0, 0
	}
	if w.FedSpace(w.Here) {
		return w.Here, 0
	}
	if p := w.Path(w.FedSpace); p != nil {
		return p[len(p)-1], len(p)
	}
	return 0, 0
}
