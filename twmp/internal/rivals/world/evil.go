package world

import "github.com/mrdon/twvault/internal/events"

// Facts about 1.03d's evil path, measured on the emulator (December
// 2026; twmp/docs/bot-playbook.md, "Crime"):
//
//   - A port's thievery menu (Rob, Steal) opens at alignment -100 or
//     lower.
//   - Jettisoning colonists outside FedSpace costs one alignment point a
//     hold, but only for the first jettison of the trader's first
//     session of the day.
//   - A Genesis torpedo's planet blown up again with an Atomic Detonator
//     gains 25 + 50 experience and costs 10 - 50 = -40 alignment, for
//     25,000 + 15,000 credits and no turns.
//   - A bust takes 10% of the experience, 1-7 holds and all cargo, and
//     the port remembers: stealing there busts again, and docking may.
const EvilAlignment = -100

// Crime is the rival's evil path today; not remembered overnight.
type Crime struct {
	Jettisoned bool // the day's jettison is done: later ones cost no alignment
	Steals     int  // steals that worked
	Stolen     int  // holds stolen
	Busts      int
	Planets    int // planets blown up
	// StoleAt is the sector of the session's last steal, worked or
	// busted: with World.LastSteal on, the game busts the next one there.
	StoleAt int
}

// crime counts today's steals, busts and planet busts from notices.
func (w *World) crime(n *events.Notice) {
	switch n.Kind {
	case "stole":
		w.Crime.Steals++
		if n.Count != nil {
			w.Crime.Stolen += *n.Count
		}
	case "busted":
		w.Crime.Busts++
	case "planet_destroyed":
		w.Crime.Planets++
	case "jettisoned":
		w.Crime.Jettisoned = true
	}
}

// Alignment is the rival's alignment, 0 if unknown.
func (w *World) Alignment() int {
	if w.Status.Alignment == nil {
		return 0
	}
	return *w.Status.Alignment
}

// Experience is the rival's experience, 0 if unknown.
func (w *World) Experience() int {
	if w.Status.Experience == nil {
		return 0
	}
	return *w.Status.Experience
}
