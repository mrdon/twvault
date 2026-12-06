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
// trips (realmShopping, from Shopping, and its own: WantStock,
// WantNight), carries them in a ship that holds what it buys on a trip
// (realmShip, from worth) and drops them on the way back to its pair
// and around it (Claim), taking another realm's thin stacks on the way
// (conquer.go). What it costs, measured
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

// holdFighters is the fighters the rival leaves in a new sector of its
// realm: knobs.K.ClaimFighters, never fewer than the area win counts
// or than stop anyone (minGuards). Each fighter above that buys no
// area: a defender's 55-75 a sector (Defend-scaled, round 3) left it
// 10-33% fewer sectors from the same purchases. A sector that was hit
// gets more (holdIn).
func holdFighters(agent.Persona) int { return max(minGuards, knobs.K.ClaimFighters) }

// holdIn is the fighters the rival keeps in sector s of its realm:
// holdFighters, or where its fighters were destroyed
// knobs.K.ClaimHits times (a hunter's or a trader's way: they pass
// again), knobs.K.ClaimThick, more for a defender. Measured (an
// emulator scenario, ~450 fights), a stack costs a StarMaster 0.71
// fighters a guard to destroy at any size from 25 to 200, so a thick
// stack doesn't make fighting it a better trade; but a hunter that
// weighs the area it takes against its losses (brain/breach.go) passes
// a stack of twice the area's count and pays its toll, to the realm.
func holdIn(w *world.World, p agent.Persona, s int) int {
	if knobs.K.ClaimHits > 0 && w.Realm.Hits[s] >= knobs.K.ClaimHits {
		return max(holdFighters(p), agent.Scale(knobs.K.ClaimThick, p.Defend))
	}
	return holdFighters(p)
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
// realm at a shop: knobs.K.ClaimShare, less for a hoarder, never more
// than all. Credits kept aboard earn a warlord nothing: they lose 10% at
// each login (from 50,000) while fighters, aboard or deployed, lose
// none; at 60% it went to bed with 150,000-450,000 aboard most nights.
func claimShare(p agent.Persona) int { return min(100, agent.Scale(knobs.K.ClaimShare, 10-p.Hoard)) }

// claimTrip is the fighters worth a trip: knobs.K.ClaimTrip sectors'.
func claimTrip(p agent.Persona) int { return holdFighters(p) * knobs.K.ClaimTrip }

// claimSpare is the fighters aboard the realm can have: all but what
// the rival keeps (realmKeep).
func claimSpare(w *world.World, p agent.Persona) int {
	return max(0, w.Fighters()-realmKeep(w, p))
}

// realmKeep is the fighters a warlord never drops: its guards for the
// night against a threat (RealmReserve, realmsafe.go), and at least
// knobs.K.ClaimKeep (more for a defender) to fight its way past guards
// (brain/breach.go beats a third of what it can spare), at most a third
// of what the ship carries. Its claim trips used to leave it empty: a
// Ferrengi's 30-90 guards at the one way out of a bubble then sealed it
// in for the rest of the season (82 sectors from day 7 to day 30). It
// no longer keeps a careful trader's DefenceFighters: once attacked,
// those were 600-3,000 its claims couldn't use, about five days of
// realm a kill; a warlord sleeps behind its stacks instead.
func realmKeep(w *world.World, p agent.Persona) int {
	lim := w.Status.ShipLimits
	if lim == nil {
		return 0
	}
	keep := min(agent.Scale(knobs.K.ClaimKeep, p.Defend), lim.Fighters/3)
	return max(keep, RealmReserve(w, p))
}

// claimable says whether the rival may claim sector s: outside
// FedSpace (the Federation shoots fighters down there), off the space
// lanes (the night clears them), not the StarDock's, not where others'
// mines or fighters are, not a class 0 port's (a lane in all but name),
// and not a beacon or a sector it was refused.
func claimable(w *world.World, s int) bool {
	sec := w.Sectors[s]
	return claimableBut(w, s) && (sec == nil || !hostileFighters(sec))
}

// claimableBut is claimable but for others' fighters there, which a
// warlord may take (conquer.go).
func claimableBut(w *world.World, s int) bool {
	if s <= 0 || w.FedSpace(s) || s == w.StarDock() || w.Lane(s) || w.Unsafe(s) || w.Mined(s) ||
		w.Realm.Barred[s] || w.Beacon(s) > 0 {
		return false
	}
	sec := w.Sectors[s]
	return sec == nil || sec.Port == nil || sec.Port.Class != 0
}

func hostileFighters(sec *events.Sector) bool {
	f := sec.Fighters
	return f != nil && f.Count > 0 && f.Owner != "yours"
}

// claimNeed is the fighters sector s needs to be held: all of them if
// it isn't, the shortfall if it lost some.
func claimNeed(w *world.World, p agent.Persona, s int) int {
	return max(0, holdIn(w, p, s)-w.Claimed(s))
}

// tripNeed is the fighters a claim trip carries to sector s: its
// claimNeed, or what taking it from another's guards takes.
func tripNeed(w *world.World, p agent.Persona, s int) int {
	if sec := w.Sectors[s]; sec != nil && hostileFighters(sec) {
		return conquerNeed(p, sec.Fighters.Count)
	}
	return claimNeed(w, p, s)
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
// sectors that need fighters (or that another's toll fighters hold and
// it can take, conquer.go), the one nearest the way from the ship to
// its home and then around it (moves from here plus moves from home),
// so a trip from the shop claims along the way back; a sector of the
// realm that needs refilling knobs.K.ClaimRefill moves nearer. A sector in a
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
		if !ok || skip[s] || !claimable(w, s) && !conquerable(w, p, s) || claimNeed(w, p, s) == 0 {
			continue
		}
		c := here[s] + dh
		if bubble[s] {
			c -= p.Defend / 4
		}
		if w.IsClaimed(s) {
			// A sector that lost its fighters (or was taken) counts
			// for nothing until refilled: in contested seasons the
			// realm grew while 80-100 of its sectors stood empty.
			c -= knobs.K.ClaimRefill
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

// evening says whether the day is down to its last shop and claim
// trip: the claim trip's reserve, the way to the shop and
// knobs.K.ClaimEvening turns to claim in. From then a warlord spends what
// it has left on fighters and drops whatever it carries, however few
// sectors' worth: by morning the credits would have lost 10%, and a
// trip's worth would wait for tomorrow's first trip. Once evening, it
// stays so for the day (Realm.Evening): the reserve and the way to the
// shop shrink as the ship nears them, and at the shop it was no longer
// evening, so it bought nothing.
func evening(w *world.World) bool {
	today := w.Date.Format("2006-01-02")
	if w.Realm.Evening == today {
		return true
	}
	t := claimReserve(w) + knobs.K.ClaimEvening
	if shop, path, ok := w.Shop(); ok && shop != w.Here {
		t += len(path) * turnsPerMove
	}
	if w.Turns() < 0 || w.Turns() > t {
		return false
	}
	w.Realm.Evening = today
	return true
}

// tripFighters is the fewest fighters worth a claim trip now: a trip's
// worth (claimTrip), or in the evening any sector's.
func tripFighters(w *world.World, p agent.Persona) int {
	if evening(w) {
		return holdFighters(p)
	}
	return claimTrip(p)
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
	if spare < hold || spare < tripFighters(w, p) && !full {
		return false
	}
	// As Claim judges it: a trip that would end before its first claim
	// (too far for the turns left, or short of what the sector needs)
	// was asked for again and again, ten times an evening.
	s, moves := nextClaim(w, p, nil)
	return s != 0 && w.Turns()-moves > claimReserve(w) && spare >= tripNeed(w, p, s)
}

// RealmWants says whether a warlord has sectors to claim (nextClaim):
// then the fighters it carries are its realm's, not an army for other
// errands (brain/plunder.go).
func RealmWants(w *world.World, p agent.Persona) bool {
	if !Warlord(w, p) {
		return false
	}
	s, _ := nextClaim(w, p, nil)
	return s != 0
}

// WantStock says whether a warlord should go and buy fighters for its
// realm now (brain/warlord.go), past the day's shop trips (errands:
// knobs.K.ShopTrips, which holds and shields share): its credits buy a
// trip's worth (realmShopping; in the evening any sector's) and there
// are the turns for a claim trip after. Three shop trips a day had it
// trade on with 300,000 aboard once holds and shields had taken two.
func WantStock(r *agent.Rival) bool {
	w, p := r.W, r.P
	if !Warlord(w, p) || w.InPod() || w.Turns() <= claimReserve(w) {
		return false
	}
	return Shopping(w, p)["fighters"] >= holdFighters(p)
}

// WantNight says whether a warlord should spend its last turns on one
// more trip to the shop, to go to bed with fighters aboard rather than
// credits: it has the turns to get there (and knobs.K.ClaimNight more at
// most, so trading isn't cut short), credits the login tax takes, and a
// sector's worth to buy. Tomorrow's first claim trip drops them. (After
// the evening's claims it traded on and went to bed with 50,000-200,000
// aboard.)
func WantNight(r *agent.Rival) bool {
	w, p := r.W, r.P
	if !Warlord(w, p) || w.InPod() || w.Credits() < taxedFrom {
		return false
	}
	shop, path, ok := w.Shop()
	if !ok {
		return false
	}
	need := 2
	if shop != w.Here {
		need += len(path)
	}
	if t := w.Turns(); t < need || t > need+knobs.K.ClaimNight || !evening(w) {
		return false
	}
	return Shopping(w, p)["fighters"] >= holdFighters(p)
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
	hold := holdIn(w, p, w.Here)
	if n := claimNeed(w, p, w.Here); n > 0 && claimable(w, w.Here) && claimSpare(w, p) >= n && !g.skip[w.Here] {
		return agent.Running, g.deploy(ctx, r, hold) // collects any tolls there too
	}
	if ok, err := collectHere(ctx, r); ok { // passing a sector of its own
		return agent.Running, err
	}
	target, moves := nextClaim(w, p, g.skip)
	if target == 0 || claimSpare(w, p) < tripNeed(w, p, target) || w.Turns()-moves <= claimReserve(w) {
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
// sectors lost theirs while it was away. Among other traders it reads
// the rankings too (free): who is evil (realmsafe.go).
func WantSurvey(w *world.World, p agent.Persona) bool {
	return Warlord(w, p) && (len(w.Claims()) > 0 || len(w.Others) > 0) && w.Realm.Listed != w.Date.Format("2006-01-02")
}

// Survey lists the rival's deployed fighters, and the rankings.
type Survey struct{}

func (*Survey) Name() string { return "survey" }

func (*Survey) Step(ctx context.Context, r *agent.Rival) (agent.Status, error) {
	w := r.W
	if len(w.Others) > 0 && len(w.Ranks) == 0 {
		if _, err := r.Do(ctx, "rankings", nil); err != nil {
			r.Logf("realm: rankings: %v", err)
		}
	}
	if len(w.Claims()) == 0 {
		return agent.Done, nil
	}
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
// fighters for the realm, as many as the ship carries, when that and
// what it carries make a trip's worth (tripFighters; or fill the ship)
// and there is somewhere to put them.
func realmShopping(w *world.World, p agent.Persona, out map[string]int, spare int64, price func(string) int64) map[string]int {
	lim := w.Status.ShipLimits
	room := lim.Fighters - w.Fighters() - out["fighters"]
	n := int(min(int64(room), spare*int64(claimShare(p))/100/price("fighters")))
	// What it carries counts toward the trip: fighters bought last
	// night make one with fewer bought this morning.
	// It buys its keep (realmKeep) with the first trip's worth.
	if n < holdFighters(p) || n+w.Fighters() < min(realmKeep(w, p)+tripFighters(w, p), lim.Fighters) {
		return out
	}
	if s, _ := nextClaim(w, p, nil); s == 0 && w.Fighters() >= tripFighters(w, p) {
		return out // nowhere known to put more
	}
	out["fighters"] += n
	return out
}

// realmShip marks down, for a warlord, a ship that can't carry the
// fighters it would buy on one trip (claimLoad), in proportion. A
// T'Khasi Orion's 750 (60 holds, 333 moves) made it 3 shop trips a day
// of 13 sectors each, and its credits went to bed aboard; a StarMaster
// (70 holds, 333 moves, 5,000 fighters) trades as well and carries a
// day's buying, so a warlord with the money for it trades up.
func realmShip(w *world.World, p agent.Persona, s events.ShipSpec, sc int) int {
	if want := claimLoad(w, p); Warlord(w, p) && s.MaxFighters < want {
		return sc * s.MaxFighters / want
	}
	return sc
}

// claimLoad is the fighters a warlord wants to carry: what its wealth
// buys (aboard and banked; the day's trading adds about as much), at
// least a trip's worth and at most knobs.K.ClaimLoad, about a day's
// buying: past that a bigger ship (a BattleShip's 10,000, a FlagShip's
// 20,000) only trades worse.
func claimLoad(w *world.World, p agent.Persona) int {
	n := int(w.Wealth() / max(1, Price(w, "fighters")))
	return max(claimTrip(p), min(n, knobs.K.ClaimLoad))
}
