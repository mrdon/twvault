package world

import (
	"encoding/json"
	"slices"

	"github.com/mrdon/twvault/internal/events"
)

// A realm is the sectors a rival holds with its own fighters, for the
// area of control ambition (goals/realm.go). Measured in 1.03d
// (December 2026): fighters left outside FedSpace and off the space
// lanes stay night after night; deploying costs no turns; `deployed`
// lists every sector of the player's own, with counts, for no turns.
// So the rival keeps its belief from its own deploys, corrects it from
// what its sessions show (its own sectors' displays, the listing,
// mail that its fighters were destroyed or cleared from a lane) and
// never from anyone else's records.

// Realm is the rival's claimed sectors.
type Realm struct {
	// Held is the fighters the rival believes it has in each sector it
	// claimed: 0 once they are gone, until it refills them. Guards left
	// with a parked ship and TransWarp beacons are not claims.
	Held map[int]int `json:"held,omitempty"`
	// Barred is sectors where a claim was refused (FedSpace the rival
	// didn't know was FedSpace): never tried again.
	Barred map[int]bool `json:"barred,omitempty"`
	// Listed is the day the rival last listed its fighters.
	Listed string `json:"listed,omitempty"`
	// Home is the sector the realm grows around when the rival works
	// no pair: where it last claimed from.
	Home int `json:"home,omitempty"`
	// Tolls is the tolls piled up in its sectors, by sector, as the
	// listing last showed them, less those collected since (tolls.go).
	Tolls map[int]int `json:"tolls,omitempty"`
	// Taken is the sectors the rival has won from another's fighters
	// (goals/conquer.go), for the log and the season's tally.
	Taken int `json:"taken,omitempty"`
	// Evening is the day the rival's last shop and claim trip began
	// (goals/realm.go evening).
	Evening string `json:"evening,omitempty"`
	// Hits is the times the rival found a sector of its realm had lost
	// fighters, by sector: someone passes there (goals/realm.go holdIn).
	Hits map[int]int `json:"hits,omitempty"`
}

// Claimed is the fighters the rival believes it holds a sector with, 0
// for none or a sector it never claimed.
func (w *World) Claimed(s int) int { return w.Realm.Held[s] }

// IsClaimed says whether the sector is one of the realm's, held or
// waiting to be refilled.
func (w *World) IsClaimed(s int) bool {
	_, ok := w.Realm.Held[s]
	return ok
}

// Claims is the realm's sectors, in order.
func (w *World) Claims() []int { return sortedKeys(w.Realm.Held) }

// RealmFighters is the fighters the rival believes hold its realm.
func (w *World) RealmFighters() int {
	n := 0
	for _, s := range w.Claims() {
		n += w.Realm.Held[s]
	}
	return n
}

// Claim records n of the rival's fighters left in sector s as part of
// its realm (a deploy sets the sector's total).
func (w *World) Claim(s, n int) {
	if w.Realm.Held == nil {
		w.Realm.Held = map[int]int{}
	}
	w.Realm.Held[s] = max(0, n)
}

// Bar records a sector the rival may not claim.
func (w *World) Bar(s int) {
	if w.Realm.Barred == nil {
		w.Realm.Barred = map[int]bool{}
	}
	w.Realm.Barred[s] = true
	delete(w.Realm.Held, s)
}

// applyRealm corrects the realm from what the rival is shown.
func (w *World) applyRealm(typ string, line []byte) {
	w.applyTolls(typ, line)
	if len(w.Realm.Held) == 0 {
		return
	}
	switch typ {
	case events.TypeDeployed:
		var d events.DeployedList
		if json.Unmarshal(line, &d) != nil || d.Item != "fighters" {
			return
		}
		got := map[int]int{}
		for _, s := range d.Sectors {
			if s.Owner == "personal" {
				got[s.Sector] = max(0, s.Count-w.parkedIn(s.Sector))
			}
		}
		// The listing is every sector of its own: a claim missing from
		// it was destroyed, whatever the mail said.
		for _, s := range w.Claims() {
			w.setHeld(s, got[s])
		}
		w.Realm.Listed = dayKey(w)
	case events.TypeSector:
		var s events.Sector
		if json.Unmarshal(line, &s) != nil || !w.IsClaimed(s.Sector) {
			return
		}
		n := 0
		if f := s.Fighters; f != nil && f.Owner == "yours" {
			n = max(0, f.Count-w.parkedIn(s.Sector))
		}
		w.setHeld(s.Sector, n)
	case events.TypeNotice:
		var n events.Notice
		if json.Unmarshal(line, &n) != nil || n.Sector == nil || !w.IsClaimed(*n.Sector) {
			return
		}
		switch n.Kind {
		case "fighters_destroyed", "fighters_lost":
			w.setHeld(*n.Sector, w.Realm.Held[*n.Sector]-deref(n.Count))
		case "lane_cleared":
			delete(w.Realm.Held, *n.Sector) // a lane: never claimed again (laneNotice)
		}
	}
}

// setHeld corrects what the rival holds sector s with to n, noting a
// fall from a full stack (the area win's 50) as a hit: one loss seen
// twice (the mail, then the listing) is one hit.
func (w *World) setHeld(s, n int) {
	n = max(0, n)
	if old := w.Realm.Held[s]; n < old && old >= fullStack {
		if w.Realm.Hits == nil {
			w.Realm.Hits = map[int]int{}
		}
		w.Realm.Hits[s]++
	}
	w.Realm.Held[s] = n
}

// fullStack is the fighters a sector counts for area with.
const fullStack = 50

// parkedIn is the guards left with the ship in s last night, which
// share the sector's count with a claim there and go back aboard.
func (w *World) parkedIn(s int) int {
	if w.ParkedAt == s {
		return w.ParkedWith
	}
	return 0
}

// Reach is the moves from sector from to every sector reachable over
// known warps without passing through one the rival keeps out of
// (Unsafe): unseen sectors next to seen ones included, as the warps
// name them.
func (w *World) Reach(from int) map[int]int {
	dist := map[int]int{from: 0}
	queue := []int{from}
	for len(queue) > 0 {
		s := queue[0]
		queue = queue[1:]
		ws := slices.Clone(w.warps(s))
		slices.Sort(ws)
		for _, n := range ws {
			if _, ok := dist[n]; !ok && !w.Unsafe(n) {
				dist[n] = dist[s] + 1
				queue = append(queue, n)
			}
		}
	}
	return dist
}
