package goals

import (
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/knobs"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
)

// A warlord at a hostile table. In round 4's mixed seasons the pirate
// destroyed the warlord on days 5-11 in four of five seeds: out of
// turns at its pair with 0-333 fighters aboard, or parked beside its
// young planet where the pirate had seen it, with 416 guards against
// 4,172. A warlord's Caution (6) is below the one that fears armed
// strangers, so it slept wherever its turns ran out until the first
// kill, and from then carried DefenceFighters (600-1,750) its claim
// trips couldn't use: the realm stood still for about five days a kill.
//
// A veteran warlord sleeps inside its own realm instead. A hunter's
// probes die at its stacks, a hunter finds ships where it saw them by
// day (the pair, the planet), and a sector whose ways in are its own
// stacks is one nobody passes through. It leaves a reserve of guards
// with the ship there, sized to the raider it knows of (guards fight
// about 2:1, and a hunter must beat them before the ship); the rest of
// its fighters stay the realm's.

// realmThreat is the most fighters a raider could bring against a
// warlord, as it sees it: an attacker or a killer in the news
// (world.Menace), or a trader the rankings show evil
// (world.KnownRaider; Survey reads them daily). 0 when none. Armed
// strangers don't count: merchants beside a warlord arm against its
// StarMaster (1,500 seen) and never attack, and a reserve and a night
// in the realm against them cost the area for nothing.
func realmThreat(w *world.World) int {
	m, _ := w.Menace(false)
	if n, f := w.KnownRaider(); n != "" {
		m = max(m, f)
	}
	return m
}

// RealmReserve is the fighters a threatened warlord keeps aboard to
// leave on guard with its ship at night: knobs.K.RealmGuard percent of
// the threat, at most knobs.K.RealmReserve and half what its ship
// carries. 0 when nothing threatens it (solo, or traders unarmed).
func RealmReserve(w *world.World, p agent.Persona) int {
	lim := w.Status.ShipLimits
	if lim == nil || !Warlord(w, p) {
		return 0
	}
	t := realmThreat(w)
	if t == 0 {
		return 0
	}
	return min(knobs.K.RealmReserve, lim.Fighters/2, max(minGuards, t*knobs.K.RealmGuard/100))
}

// RealmWary says whether a warlord ends today parked (park.go Wary):
// something threatens it. Alone, or among unarmed traders, it trades
// to its last turn as before.
func RealmWary(w *world.World, p agent.Persona) bool {
	return knobs.K.RealmBedHops > 0 && Warlord(w, p) && !w.InPod() && realmThreat(w) > 0
}

// RealmBed is the sector of its realm a wary warlord sleeps in, 0 for
// none: one it holds with a full stack, not a port's (traders are seen
// at ports, and hunters look where they saw them), no other trader
// seen there lately, with at most knobs.K.RealmBedOpen neighbours it
// doesn't hold (the ways in not through its stacks), within
// knobs.K.RealmBedHops moves. Fewest moves plus twice the open ways
// wins; ties go to the lower sector.
func RealmBed(w *world.World, p agent.Persona) int {
	if !RealmWary(w, p) || len(w.Realm.Held) == 0 {
		return 0
	}
	dist := w.Reach(w.Here)
	best, cost := 0, 0
	for _, s := range w.Claims() {
		d, ok := dist[s]
		if !ok || d > knobs.K.RealmBedHops || w.Claimed(s) < minGuards || !claimableBut(w, s) || w.SeenAt(s) != "" {
			continue
		}
		if sec := w.Sectors[s]; sec != nil && sec.Port != nil || w.LastPair != nil && (s == w.LastPair.Buy || s == w.LastPair.Sell) {
			continue
		}
		open := 0
		for _, n := range w.Neighbours(s) {
			if w.Claimed(n) < minGuards {
				open++
			}
		}
		if open > knobs.K.RealmBedOpen {
			continue
		}
		if c := d + 2*open; best == 0 || c < cost {
			best, cost = s, c
		}
	}
	return best
}

// RealmStay is the fighters of the realm in sector s that stay there
// when the ship's guards go back aboard: a claim shares the sector's
// count with guards parked beside it (a deploy sets the total).
func RealmStay(w *world.World, s int) int { return w.Claimed(s) }

// RealmStayMode is the mode the realm's fighters in sector s go back
// to once the guards are recalled: the realm's toll, not the guards'
// defensive mode ("" for no claim there).
func RealmStayMode(w *world.World, p agent.Persona, s int) string {
	if w.Claimed(s) == 0 {
		return ""
	}
	return claimMode(p)
}

// The realm's treasury. A warlord that sleeps in its citadel puts what
// is aboard into the treasury at bedtime (remain.go), out of the login
// tax and earning 4% a night, and nothing ever took it out: solo
// warlords ended seasons with 0.4M there, some 2,500 fighters (5% of
// the area) never bought. So in the morning, when the treasury holds
// knobs.K.RealmDraw or more and the realm has sectors to claim, it
// draws it all for fighters (the night's interest included).

// WantRealmDraw says whether a warlord should draw its treasuries for
// the realm now: they hold knobs.K.RealmDraw or more, there are sectors
// to claim, it is morning (more than half the day's turns left) and
// the vault is within knobs.K.RealmDrawTrip turns.
func WantRealmDraw(w *world.World, p agent.Persona) bool {
	if knobs.K.RealmDraw <= 0 || !Warlord(w, p) || w.InPod() || w.Treasuries() < int64(knobs.K.RealmDraw) {
		return false
	}
	v := vault(w, p)
	if v == nil || w.TurnsAtLogin == nil || w.Turns()*2 < *w.TurnsAtLogin || turnsTo(w, v.Sector) > knobs.K.RealmDrawTrip {
		return false
	}
	return RealmWants(w, p)
}

// RealmDraw is the goal drawing all of a warlord's treasuries.
func RealmDraw(w *world.World) *Stash { return &Stash{Draw: w.Treasuries()} }
