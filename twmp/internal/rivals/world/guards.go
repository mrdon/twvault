package world

import (
	"slices"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/knobs"
)

// Danger from mines lasts: mines stay until someone sweeps them. But
// fighters guarding a sector are often a careful trader's, left with
// its ship overnight and recalled next morning (goals/park.go), and a
// rival never goes back into danger to see it gone. Remembered for
// good, a few nights of parked ships would wall off every lane they
// lie near, so danger from fighters alone is forgiven after
// knobs.K.GuardDays; if the guards are still there, the next encounter
// marks it again.

// A handful of guards (fewer than knobs.K.TrickleGuards) is a flag,
// often one fighter dropped to watch a sector: it doesn't wall the
// sector off. A rival meeting them fights through or pays their toll
// (brain/breach.go); one that can't marks the sector (MarkDanger).

// Trickle says whether so few guards are a flag, not danger.
func Trickle(count int) bool { return count < knobs.K.TrickleGuards }

// MarkDanger walls a sector off: guards the rival couldn't get past.
func (w *World) MarkDanger(s int) {
	w.danger(s)
	if w.GuardSeen == nil {
		w.GuardSeen = map[int]string{}
	}
	w.GuardSeen[s] = dayKey(w)
}

// dangerFrom notes the danger a sector display (or scan) shows. Toll
// fighters are not danger: they let a ship pass for 5 credits a
// fighter, which breach pays; a rival that can't afford it marks the
// sector then. (A warlord's realm is toll fighters across a fifth of
// the universe: walled off, it would leave traders no lanes.)
func (w *World) dangerFrom(v *events.SectorView) {
	if w.ferrengal(v) {
		w.danger(v.Sector)
		delete(w.GuardSeen, v.Sector) // never forgiven
		return
	}
	toll := v.Fighters != nil && v.Fighters.Mode == "toll"
	mines, fighters := hostile(v.Mines), hostile(v.Fighters) && !Trickle(v.Fighters.Count) && !toll
	if !mines && !fighters {
		return
	}
	w.danger(v.Sector)
	if mines {
		delete(w.GuardSeen, v.Sector)
		return
	}
	if w.GuardSeen == nil {
		w.GuardSeen = map[int]string{}
	}
	w.GuardSeen[v.Sector] = dayKey(w)
}

// clearFrom drops the danger of a sector seen up close with no one
// else's mines or fighters left: the ship is in it, so the display is
// the whole truth (a scan from afar may miss what a density can't
// tell). Without it a sector the player cleared stayed walled off for
// GuardDays. Ferrengal and a sector that hurt the ship stay danger.
func (w *World) clearFrom(v *events.SectorView) {
	if w.ferrengal(v) || w.Scarred(v.Sector) || hostile(v.Mines) || hostile(v.Fighters) {
		return
	}
	delete(w.Danger, v.Sector)
	delete(w.GuardSeen, v.Sector)
}

// Forgive drops the danger of sectors guarded by fighters alone and
// not seen so for knobs.K.GuardDays, and of scars healed (scars.go),
// and returns them in order. A scarred sector's guards are not
// forgiven: they hurt the rival.
func (w *World) Forgive() []int {
	out := w.healScars()
	for _, s := range sortedKeys(w.GuardSeen) {
		if w.Age(w.GuardSeen[s]) < knobs.K.GuardDays || w.Scarred(s) {
			continue
		}
		delete(w.GuardSeen, s)
		delete(w.Danger, s)
		delete(w.Guards, s)
		out = append(out, s)
	}
	slices.Sort(out)
	return out
}

// The Ferrengi home world, Ferrengal, destroyed rivals' ships on plain
// trade moves through its sector (seasons, December 2026), though a
// display or scan may show it as an unowned planet with no fighters.
// Its sector is danger for good, never dared (Unsafe), so every course
// and trade route goes around it. Not for a player's helper
// (PlainFerrengal): a player may fight their way in and conquer it.
const ferrengalName = "Ferrengal"

func (w *World) ferrengal(v *events.SectorView) bool {
	if w.PlainFerrengal {
		return false
	}
	for _, p := range v.Planets {
		if p.Name == ferrengalName {
			return true
		}
	}
	return false
}

// Deadly says whether sector s is one no rival enters, dared or not:
// Ferrengal's, as last displayed or scanned.
func (w *World) Deadly(s int) bool {
	if v := w.Sectors[s]; v != nil && w.ferrengal(&v.SectorView) {
		return true
	}
	v := w.Scanned[s]
	return v != nil && w.ferrengal(v)
}
