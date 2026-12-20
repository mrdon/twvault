package world

import (
	"fmt"
	"slices"

	"github.com/mrdon/twvault/twmp/internal/rivals/knobs"
)

// What a careful trader fears, and where it hides. A merchant's
// Freighter carries 300 fighters at most, and merchants buy few, so a
// trader seen with more, or flying a warship, is arming to attack: a
// ship parked overnight loses every credit aboard to one (COMBAT.md in
// the rival lab). Only such sightings, and attacks on the rival itself,
// make it careful: with no one hunting, caution costs nothing.

// Menace is the most fighters an attacker could bring against the
// rival now, and who, for the log; 0 and "" when no one threatens it.
// It counts traders known to attack: anyone who attacked the rival
// lately, whether seen since or not, and traders the news says
// destroyed something within GrudgeDays. With strangers, it also counts traders
// seen lately with more than knobs.K.ArmedFrom fighters or in a
// warship with any: they may be arming to hunt, or only arming to
// defend, as careful traders do, so only the most careful heed them
// (goals.menace) and caution doesn't spread from one careful trader
// to every merchant that meets it.
func (w *World) Menace(strangers bool) (int, string) {
	most, why := 0, ""
	for _, name := range w.OthersByName() {
		s := w.Others[name]
		g := w.Grudges[name]
		wronged := g != nil && w.Age(g.Date) <= knobs.K.GrudgeDays
		killer := w.Age(w.Killers[name]) <= knobs.K.GrudgeDays
		if !wronged && (w.Age(s.Date) > knobs.K.ThreatDays || !strangers && !killer) {
			continue
		}
		war := w.Warship(s.ShipType)
		f := s.Fighters
		switch {
		case wronged, killer:
			f = max(f, knobs.K.WrongedThreat)
		case war && f > 0:
			f = max(f, knobs.K.ArmedFrom) // it arms as it goes
		case f < knobs.K.ArmedFrom:
			continue
		}
		if f > most {
			most = f
			why = fmt.Sprintf("%s (%s, %d fighters, seen in %d %dd ago)", name, s.ShipType, s.Fighters, s.Sector, w.Age(s.Date))
			if wronged {
				why = fmt.Sprintf("%s (attacked us %dd ago)", name, w.Age(g.Date))
			}
		}
	}
	// So is a trader the news says destroyed something lately: known
	// for it as long as a grudge lasts, and taken to bring as much as
	// an attacker never seen (unless seen with more, above).
	for _, name := range sortedNames(w.Killers) {
		if name != w.Status.Trader && w.Age(w.Killers[name]) <= knobs.K.GrudgeDays && knobs.K.WrongedThreat > most {
			most = knobs.K.WrongedThreat
			why = fmt.Sprintf("%s (destroyed a ship, news %dd ago)", name, w.Age(w.Killers[name]))
		}
	}
	// An attacker not seen since is still out there.
	for _, name := range sortedNames(w.Grudges) {
		g := w.Grudges[name]
		if w.Others[name] == nil && w.Age(g.Date) <= knobs.K.GrudgeDays && knobs.K.WrongedThreat > most {
			most = knobs.K.WrongedThreat
			why = fmt.Sprintf("%s (attacked us %dd ago)", name, w.Age(g.Date))
		}
	}
	return most, why
}

func sortedNames[T any](m map[string]T) []string {
	var out []string
	for n := range m {
		out = append(out, n)
	}
	slices.Sort(out)
	return out
}

// Warship says whether a ship type is built to attack: it sends at
// least knobs.K.WarshipAttack fighters a wave. False while the
// catalogue is unread.
func (w *World) Warship(shipType string) bool {
	s, ok := w.ShipClass(shipType)
	return ok && s.FightersPerAttack >= knobs.K.WarshipAttack
}

// ParkSpot is where to leave the ship overnight, at most hops moves
// away, and the moves there (nil: stay here). Hunters find parked ships
// from sightings, and traders are sighted where traders go: ports, and
// above all the rival's own pair, which it works all day. So it prefers
// a sector seen up close with no port, off its pair, where no one else
// has been seen (never one with another ship in it, nor a space lane, where
// the night's maintenance destroys guards: lanes.go), ideally a dead end (one way in, nobody passing
// through); then fewer moves. Never FedSpace or the StarDock (towed
// out, and fighters can't guard there), nor danger, nor beside one of
// its planets a raider hit lately (Raided).
func (w *World) ParkSpot(hops int) (int, []int) { return w.ParkSpotStyled(hops, "") }

// ParkSpotStyled is ParkSpot leaning toward a style of hiding place
// (parkstyle.go).
func (w *World) ParkSpotStyled(hops int, style ParkStyle) (int, []int) {
	type cand struct {
		s, cost int
		path    []int
	}
	// Others seen lately, and the sectors next to them. A sector with
	// another ship in it is out: guards stop ships coming in, not one
	// already there, so a hunter that quit in the spot overnight would
	// find the ship unguarded at its next login.
	near, taken := map[int]bool{}, map[int]bool{}
	for _, name := range w.OthersByName() {
		if s := w.Others[name]; w.Age(s.Date) <= knobs.K.ThreatDays {
			near[s.Sector], taken[s.Sector] = true, true
			for _, n := range w.warps(s.Sector) {
				near[n] = true
			}
		}
	}
	// The pair's ports, and the sectors beside them: a holo scan from
	// either port shows those, and a probe sent to the pair passes
	// them. Rivals in a 7-day game slept a warp or two off their pair
	// and were found there.
	lanes, beside := map[int]bool{}, map[int]bool{}
	if p := w.LastPair; p != nil {
		lanes[p.Buy], lanes[p.Sell] = true, true
		for _, port := range []int{p.Buy, p.Sell} {
			for _, n := range w.warps(port) {
				beside[n] = true
			}
		}
	}
	best := cand{s: -1}
	consider := func(s int, path []int) {
		sec := w.Sectors[s]
		if w.FedSpace(s) || sec == nil || s == w.StarDock() || w.Unsafe(s) || w.Guards[s].Count > 0 || taken[s] || w.Lane(s) || w.Raided(s) {
			return
		}
		// A hop further costs half a point: a dead end three warps off
		// beats a corridor beside the pair.
		cost := (len(path) + 1) / 2
		if beside[s] {
			cost += 3
		}
		if sec.Port != nil {
			cost += 4
		}
		if lanes[s] {
			cost += 6
		}
		if near[s] {
			cost += 3
		}
		if n := len(w.warps(s)); n > 1 {
			cost += min(n-1, 3)
		} else if n == 1 {
			// A dead end, whatever the night's style: one way in for
			// guards to hold and no way through for a probe. A
			// corridor's bonus once beat it every night.
			cost -= 6
		}
		cost -= w.styleBonus(style, s)
		if best.s < 0 || cost < best.cost {
			best = cand{s, cost, path}
		}
	}
	// Breadth first from here, sectors in order, so the same map always
	// gives the same spot.
	prev := map[int]int{w.Here: w.Here}
	level := []int{w.Here}
	consider(w.Here, nil)
	for d := 1; d <= hops && len(level) > 0; d++ {
		var next []int
		for _, s := range level {
			ws := slices.Clone(w.warps(s))
			slices.Sort(ws)
			for _, n := range ws {
				if _, ok := prev[n]; ok || w.Unsafe(n) {
					continue
				}
				prev[n] = s
				next = append(next, n)
				var p []int
				for x := n; x != w.Here; x = prev[x] {
					p = append([]int{x}, p...)
				}
				consider(n, p)
			}
		}
		level = next
	}
	if best.s < 0 {
		return 0, nil
	}
	return best.s, best.path
}

// ShipsHere says whether another trader's ship was seen in the rival's
// sector today.
func (w *World) ShipsHere() bool {
	for _, name := range w.OthersByName() {
		if s := w.Others[name]; s.Sector == w.Here && w.Age(s.Date) == 0 {
			return true
		}
	}
	return false
}

// RaiderRanked is a trader today's rankings show evil, other than the
// rival, or in a warship and seen lately in sector s, the planet's: one
// that may land on a young planet and empty its treasury
// (goals/vaultsafe.go). A warship alone is no sign: merchants and
// warlords fly StarMasters, and flagging them kept merchants' money
// out of their level 1 treasuries for days (round 3: 22 such holds,
// mostly the warlord or the baron). "" when none, or the rankings are
// unread today (they are not remembered).
func (w *World) RaiderRanked(s int) string {
	var names []string
	for n := range w.Ranks {
		names = append(names, n)
	}
	slices.Sort(names)
	for _, n := range names {
		r := w.Ranks[n]
		if n == w.Status.Trader {
			continue
		}
		o := w.Others[n]
		seen := o != nil && o.Sector == s && w.Age(o.Date) <= knobs.K.ThreatDays
		if r.Alignment != nil && *r.Alignment < 0 || w.Warship(r.Ship) && seen {
			return n
		}
	}
	return ""
}

// SeenAt is a trader other than the rival seen in sector s within
// ThreatDays, "" when none: at a planet's sector, likely one that
// landed or will.
func (w *World) SeenAt(s int) string {
	for _, n := range w.OthersByName() {
		if o := w.Others[n]; o.Sector == s && n != w.Status.Trader && w.Age(o.Date) <= knobs.K.ThreatDays {
			return n
		}
	}
	return ""
}
