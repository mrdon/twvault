package world

import (
	"encoding/json"
	"slices"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/knobs"
)

// What the rival's own losses teach it, kept across days. A mixed
// season's merchant (round 3, seed 7) was robbed, then lost seven
// rebought freighters in ten days to sectors holding offensive fighters
// or mines: the game added each to its avoid list, but a new ship's
// list starts over, and the rival's own danger map forgave fighters
// after two days. So a sector where the ship died, or offensive
// fighters or mines hit it, is a Scar: danger for knobs.K.ScarDays,
// told to the game's plotter each day (brain/day.go avoidDanger).
//
// Only a rival that doesn't hunt heeds scars (HeedScars): a hunter's
// hits come from fights it chose, at planets and ships it means to go
// back to. Hits in a sector the rival dared to fight into (Dared) are
// its own doing, not a trap, and are not scars either.

// Survival is what the rival's losses taught it: scars by sector, the
// days it lost ships, raids on its planets by planet name, and the most
// fighters others were seen with. HeedScars (set each day by the brain)
// says whether scars wall sectors off for it; not remembered.
type Survival struct {
	Scars     map[int]*Scar
	Wrecks    []string
	Raids     map[string]*Raid
	Armed     map[string]*Armed
	HeedScars bool
}

// Scar is a sector that hurt the rival: the day, and whether the scar
// alone made it danger (so its end lifts the danger).
type Scar struct {
	Date   string `json:"date"`
	Walled bool   `json:"walled,omitempty"`
}

// Raid is someone landing on, or attacking, one of the rival's planets,
// as its mail told it.
type Raid struct {
	Who  string `json:"who"`
	Date string `json:"date"`
}

// Armed is the most fighters a trader was seen with, and when.
type Armed struct {
	Fighters int    `json:"fighters"`
	Date     string `json:"date"`
}

// applyScars folds in the notices that scar the rival or tell of a raid.
func (w *World) applyScars(typ string, line []byte) {
	switch typ {
	case events.TypeNotice:
		var n events.Notice
		if json.Unmarshal(line, &n) == nil {
			w.scarNotice(&n)
		}
	case events.TypeSector:
		var s events.Sector
		if json.Unmarshal(line, &s) == nil && s.Fighters != nil && hostile(s.Fighters) && s.Fighters.Mode == "offensive" {
			w.scar(s.Sector) // they attack whoever enters: no toll, no stop
		}
	}
}

func (w *World) scarNotice(n *events.Notice) {
	today := dayKey(w)
	switch n.Kind {
	case "ship_destroyed":
		w.Wrecks = append(w.Wrecks, today)
		if len(w.Wrecks) > 8 {
			w.Wrecks = w.Wrecks[len(w.Wrecks)-8:]
		}
		if n.Sector != nil {
			w.scar(*n.Sector) // the game names a sector only for fighters or mines
		}
	case "mine_hit":
		if n.Sector != nil {
			w.scar(*n.Sector)
		}
	case "attacked":
		// Not a planet's fighters met landing, which only a raider
		// does, and not where the rival chose to fight.
		if n.Sector != nil && n.Planet == "" && w.Estate.onPrize == nil && !w.Dared[*n.Sector] {
			w.scar(*n.Sector)
		}
	case "planet_invaded", "fighters_destroyed", "shields_destroyed":
		if n.Planet != "" && n.Who != "" {
			if w.Raids == nil {
				w.Raids = map[string]*Raid{}
			}
			w.Raids[n.Planet] = &Raid{Who: n.Who, Date: today}
		}
	}
}

// scar marks sector s as one that hurt the rival, today.
func (w *World) scar(s int) {
	if !w.HeedScars || s <= 0 || w.FedSpace(s) {
		return
	}
	if w.Scars == nil {
		w.Scars = map[int]*Scar{}
	}
	walled := !w.Danger[s]
	if old := w.Scars[s]; old != nil {
		walled = old.Walled
	}
	w.Scars[s] = &Scar{Date: dayKey(w), Walled: walled}
	w.danger(s)
}

// Scarred says whether sector s hurt the rival within knobs.K.ScarDays.
func (w *World) Scarred(s int) bool {
	sc := w.Scars[s]
	return sc != nil && w.Age(sc.Date) < knobs.K.ScarDays
}

// healScars drops scars older than knobs.K.ScarDays, and the danger
// they alone made, and returns the sectors no longer danger, in order.
func (w *World) healScars() []int {
	var out []int
	for _, s := range sortedKeys(w.Scars) {
		sc := w.Scars[s]
		if w.Age(sc.Date) < knobs.K.ScarDays {
			continue
		}
		delete(w.Scars, s)
		if _, guarded := w.GuardSeen[s]; sc.Walled && !guarded {
			delete(w.Danger, s)
			out = append(out, s)
		}
	}
	return out
}

// Struck says whether something hurt the rival's ship within
// knobs.K.StruckDays: offensive fighters, mines, or a lost ship. It is
// trading among such stacks, and should carry shields
// (goals/survive.go).
func (w *World) Struck() bool {
	for _, s := range sortedKeys(w.Scars) {
		if w.Age(w.Scars[s].Date) < knobs.K.StruckDays {
			return true
		}
	}
	return w.Shaken()
}

// Shaken says whether the rival lost knobs.K.ShakenDeaths ships within
// knobs.K.ShakenDays days: it keeps to the safest pair (goals/pairs.go).
func (w *World) Shaken() bool {
	n := 0
	for _, d := range w.Wrecks {
		if w.Age(d) < knobs.K.ShakenDays {
			n++
		}
	}
	return knobs.K.ShakenDeaths > 0 && n >= knobs.K.ShakenDeaths
}

// RaidedBy is who attacked or landed on the rival's planet named name
// within knobs.K.GrudgeDays, as its mail said; "" for no one.
func (w *World) RaidedBy(name string) string {
	if r := w.Raids[name]; r != nil && w.Age(r.Date) <= knobs.K.GrudgeDays {
		return r.Who
	}
	return ""
}

// Raided says whether sector s holds one of the rival's planets that a
// raider attacked, landed on or emptied within knobs.K.GrudgeDays: the
// raider comes back, and hunts a ship it finds there (round 3: a
// merchant that stopped sleeping on its robbed planet parked beside it
// instead, and lost two ships there).
func (w *World) Raided(s int) bool {
	for _, pl := range w.Estate.Planets {
		if pl.Sector == s && (w.RaidedBy(pl.Name) != "" || w.Age(pl.Robbed) <= knobs.K.GrudgeDays) {
			return true
		}
	}
	return false
}

// noteArmed remembers the most fighters a trader was seen with.
func (w *World) noteArmed(name string, fighters int) {
	if fighters <= 0 {
		return
	}
	if w.Armed == nil {
		w.Armed = map[string]*Armed{}
	}
	a := w.Armed[name]
	if a == nil || fighters >= a.Fighters || w.Age(a.Date) > knobs.K.ArmedDays {
		w.Armed[name] = &Armed{Fighters: fighters, Date: dayKey(w)}
	}
}

// SeenArmed is the most fighters trader name was seen with within
// knobs.K.ArmedDays, 0 if none.
func (w *World) SeenArmed(name string) int {
	if a := w.Armed[name]; a != nil && w.Age(a.Date) <= knobs.K.ArmedDays {
		return a.Fighters
	}
	return 0
}

// KnownRaider is the trader most to be feared by a treasury: one known
// to take what isn't its own (evil in the rankings, a killer in the
// news, or one who attacked the rival lately), and the fighters it may
// bring, the most it was seen with or knobs.K.WrongedThreat if more.
// "", 0 when there is none.
func (w *World) KnownRaider() (string, int) {
	var names []string
	add := func(n string) {
		if n != "" && n != w.Status.Trader && !slices.Contains(names, n) {
			names = append(names, n)
		}
	}
	for _, n := range sortedNames(w.Standings) {
		if w.Standings[n].Alignment < 0 {
			add(n)
		}
	}
	for _, n := range sortedNames(w.Ranks) {
		if a := w.Ranks[n].Alignment; a != nil && *a < 0 {
			add(n)
		}
	}
	for _, n := range sortedNames(w.Killers) {
		if w.Age(w.Killers[n]) <= knobs.K.GrudgeDays {
			add(n)
		}
	}
	for _, n := range sortedNames(w.Grudges) {
		if w.Age(w.Grudges[n].Date) <= knobs.K.GrudgeDays {
			add(n)
		}
	}
	slices.Sort(names)
	best, most := "", 0
	for _, n := range names {
		if f := max(w.SeenArmed(n), knobs.K.WrongedThreat); f > most {
			best, most = n, f
		}
	}
	return best, most
}

// WayIn is the sectors kept out of (Unsafe, but not Deadly) on the way
// to sector s that crosses fewest of them, in order; nil when s is
// reachable without any, or not at all. A scar or a death can wall
// off the only way to the rival's own planet: in a round 3 with2m
// season a merchant lost a ship in the one sector before its planet,
// and for its last five days couldn't reach its 6.3M treasury.
func (w *World) WayIn(s int) []int {
	if s == w.Here || w.Deadly(s) {
		return nil
	}
	cost := map[int]int{w.Here: 0}
	prev := map[int]int{}
	// 0-1 search: a step into a kept-out sector costs 1, others 0;
	// warps in sorted order keep ties the same from run to run.
	queue := []int{w.Here}
	for len(queue) > 0 {
		at := queue[0]
		queue = queue[1:]
		ws := slices.Clone(w.warps(at))
		slices.Sort(ws)
		for _, n := range ws {
			if w.Deadly(n) {
				continue
			}
			c := cost[at]
			if w.Unsafe(n) {
				c++
			}
			if old, ok := cost[n]; ok && old <= c {
				continue
			}
			cost[n], prev[n] = c, at
			if c == cost[at] {
				queue = append([]int{n}, queue...)
			} else {
				queue = append(queue, n)
			}
		}
	}
	if c, ok := cost[s]; !ok || c == 0 {
		return nil
	}
	var out []int
	for at := s; at != w.Here; at = prev[at] {
		if w.Unsafe(at) {
			out = append([]int{at}, out...)
		}
	}
	return out
}

// HasPlanetIn says whether one of the rival's planets is in sector s.
func (w *World) HasPlanetIn(s int) bool {
	for _, pl := range w.Estate.Planets {
		if pl.Sector == s {
			return true
		}
	}
	return false
}
