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

// dangerFrom notes the danger a sector display (or scan) shows.
func (w *World) dangerFrom(v *events.SectorView) {
	mines, fighters := hostile(v.Mines), hostile(v.Fighters)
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
