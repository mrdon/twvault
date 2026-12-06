package world

import (
	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/knobs"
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

// Forgive drops the danger of sectors guarded by fighters alone and
// not seen so for knobs.K.GuardDays, and returns them in order.
func (w *World) Forgive() []int {
	var out []int
	for _, s := range sortedKeys(w.GuardSeen) {
		if w.Age(w.GuardSeen[s]) < knobs.K.GuardDays {
			continue
		}
		delete(w.GuardSeen, s)
		delete(w.Danger, s)
		delete(w.Guards, s)
		out = append(out, s)
	}
	return out
}
