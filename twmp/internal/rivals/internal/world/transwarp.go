package world

import (
	"encoding/json"
	"slices"
	"strings"

	"github.com/mrdon/twvault/internal/events"
)

// TransWarp in 1.03d, measured on the emulator (December 2026): the
// drive (50,000 at the Emporium) fits only the Imperial StarShip, which
// only the commissioned may buy. A jump costs 3 fuel ore a hop of the
// shortest path and one turn, and locks only on to the player's own
// fighters deployed in the target sector: not a planet's fighters, and
// never FedSpace (sectors 1-10 and the StarDock's), where the
// Federation shoots fighters down, commission or not. With no lock the
// game offers a blind jump; one measured from 5 hops landed in a solid
// mass and destroyed the ship. So a rival never jumps blind: its
// beacons are a few fighters at its planets and at a gate, the
// sector outside FedSpace nearest Terra, off the space lanes (where
// the night's maintenance clears fighters).

// JumpFuel is the fuel ore a jump takes for each hop.
const JumpFuel = 3

// StarShip says whether a ship type is the Imperial StarShip, the only
// ship with a TransWarp drive.
func StarShip(shipType string) bool { return strings.Contains(shipType, "Imperial StarShip") }

// HasDrive says whether the ship has a TransWarp drive, as the rival
// knows from buying one for the ship it flies.
func (w *World) HasDrive() bool { return w.Estate.Drive && StarShip(w.Status.ShipType) }

// Beacon says how many of its fighters the rival believes guard a
// sector as a TransWarp beacon.
func (w *World) Beacon(s int) int { return w.Estate.Beacons[s] }

// DropBeacon forgets a beacon: a jump found no lock there. Fighters
// that vanish overnight with no mail (someone shot them, or a lane the
// rival never charted) make a poor gate: Gate passes it over from now.
func (w *World) DropBeacon(s int) {
	delete(w.Estate.Beacons, s)
	if w.Estate.Vanished == nil {
		w.Estate.Vanished = map[int]bool{}
	}
	w.Estate.Vanished[s] = true
	if w.Estate.Gate == s {
		w.Estate.Gate = 0
	}
}

// applyDrive folds in what the drive and beacons depend on: the drive
// bought, the ship changed, fighters left as a beacon, the Federation
// clearing a lane.
func (w *World) applyDrive(typ string, line []byte) {
	e := &w.Estate
	switch typ {
	case events.TypeBuy:
		var b events.Buy
		if json.Unmarshal(line, &b) == nil && b.Item == "transwarp" && b.Count > 0 {
			e.Drive = true
		}
	case events.TypeDone:
		var d events.Done
		if json.Unmarshal(line, &d) == nil && d.Action == "buy_ship" && d.OK {
			e.Drive = false // a new ship comes without one
		}
	case events.TypeDeploy:
		var d events.Deploy
		if json.Unmarshal(line, &d) != nil || d.Item != "fighters" || e.Beacons == nil {
			break
		}
		s := w.Here
		if d.Sector != nil {
			s = *d.Sector
		}
		if _, ok := e.Beacons[s]; ok {
			e.setBeacon(s, d.Count) // parking or unparking where a beacon stands
		}
	case events.TypeSector:
		var s events.Sector
		if json.Unmarshal(line, &s) == nil && s.Fighters != nil && s.Fighters.Owner == "yours" {
			if _, ok := e.Beacons[s.Sector]; ok {
				e.setBeacon(s.Sector, s.Fighters.Count)
			}
		}
	case events.TypeNotice:
		var n events.Notice
		if json.Unmarshal(line, &n) == nil && n.Kind == "lane_cleared" && n.Sector != nil {
			delete(e.Beacons, *n.Sector)
		}
	}
}

func (e *Estate) setBeacon(s, n int) {
	if n <= 0 {
		delete(e.Beacons, s)
		return
	}
	e.Beacons[s] = n
}

// MarkBeacon records fighters the rival just left as a beacon.
func (w *World) MarkBeacon(s, n int) {
	if w.Estate.Beacons == nil {
		w.Estate.Beacons = map[int]int{}
	}
	w.Estate.setBeacon(s, n)
}

// Hops is the warps from one sector to another over known warps, -1
// when no way is known.
func (w *World) Hops(from, to int) int {
	if d, ok := w.hops(from)[to]; ok {
		return d
	}
	return -1
}

// Gate is the best sector for a beacon by Terra: outside FedSpace,
// off the lanes, not guarded by anyone else, as few hops from Sol as
// can be; 0 while none is known.
func (w *World) Gate() int {
	if g := w.Estate.Gate; g != 0 && !w.Lane(g) && !w.Unsafe(g) {
		return g // the one with the beacon: a better one found later isn't worth another
	}
	d := w.hops(1)
	var best []int
	for s, n := range d {
		if w.FedSpace(s) || w.Lane(s) || w.Unsafe(s) || w.Sectors[s] == nil || w.Estate.Vanished[s] {
			continue
		}
		if len(best) == 0 || n < d[best[0]] {
			best = []int{s}
		} else if n == d[best[0]] {
			best = append(best, s)
		}
	}
	if len(best) == 0 {
		return 0
	}
	slices.Sort(best)
	return best[0] // the lowest of the nearest, so the choice is stable
}

// FuelAboard is the fuel ore in the holds.
func (w *World) FuelAboard() int { return w.Cargo("fuel_ore") }

// estateGoals are the goals that work the rival's planets, by name.
var estateGoals = []string{"genesis", "citadel", "commission", "stash", "colonize", "haul", "sell", "drive", "beacon"}

// EstateTurns is today's turns spent on the planets' errands.
func (w *World) EstateTurns() int {
	n := 0
	for _, g := range estateGoals {
		n += w.TurnsBy[g]
	}
	return n
}
