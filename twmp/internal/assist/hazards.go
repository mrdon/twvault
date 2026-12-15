package assist

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mrdon/twvault/internal/events"
)

// Hazards are sectors the ship was hurt or destroyed in, or that the
// game avoids. The helper keeps out of them until a later display of
// the sector shows no one else's fighters or mines there (upClose), or
// the player forgets one (the "forget" item); only the player knows
// when the game's avoid list was cleared.

// hazard is a remembered hazard: why and the day it was marked.
type hazard struct {
	Why  string `json:"why"`
	Date string `json:"date,omitempty"`
}

// Why a sector is a hazard.
const (
	avoided   = "avoided by the game"
	destroyed = "ship destroyed"
)

// hazard says whether the ship was hurt or destroyed in a sector, or
// the game avoids it.
func (h *helper) hazard(s int) bool {
	_, ok := h.nb.Hazards[s]
	return ok || h.w.Avoids[s] || h.avoidNote(s)
}

// unsafe says whether routes keep out of a sector: a hazard, or seen
// holding someone else's mines or fighters.
func (h *helper) unsafe(s int) bool { return h.hazard(s) || h.w.Unsafe(s) || h.suspected(s) }

// hurt notes a notice that hurt the ship: the sector becomes a hazard
// and the errand under way stops; a destroyed ship ends it, and the
// helper's errands, for the rest of the call.
func (h *helper) hurt(n *events.Notice) {
	why := harmed(n)
	if why == "" && n.Kind != "ship_destroyed" {
		return
	}
	s := h.hurtIn(n)
	if n.Kind == "ship_destroyed" {
		if n.Sector == nil && h.lastHurt != 0 {
			s = h.lastHurt // the mines that did it named (or moved into) it
		}
		note := "Ship destroyed."
		if s != 0 {
			note = fmt.Sprintf("Ship destroyed in %d.", s)
		}
		h.destroyed, h.wrecked = note, true
		h.mark(s, destroyed)
		// Until a status says otherwise, the player flies the pod.
		h.self.Status.ShipType = "Escape Pod"
		if h.errand == nil {
			h.setNote(fail(note))
		}
		return
	}
	h.lastHurt = s
	if so := h.scriptStops(); so != nil && !so.Damage {
		// A script that fights on: its losses are its own doing, and
		// marking where it fought would keep its moves out.
		return
	}
	h.mark(s, n.Kind)
	if h.errand != nil && h.harm == "" {
		h.harm = why
	}
}

// hurtIn is the sector a notice hurt the ship in: its own when it
// names one; else the sector the errand's move was entering (mines go
// off on arrival, and an escape pod may be back where it set out:
// marking that would leave the deadly one open). Only with neither is
// it where the ship is.
func (h *helper) hurtIn(n *events.Notice) int {
	switch {
	case n.Sector != nil:
		return *n.Sector
	case h.errand != nil && h.sent.action == "move" && h.sent.to != 0:
		return h.sent.to
	}
	return h.w.Here
}

func (h *helper) mark(s int, why string) {
	if s == 0 {
		return
	}
	if h.nb.Hazards == nil {
		h.nb.Hazards = map[int]hazard{}
	}
	// Mines then fighters in one move are both kept, the first first:
	// the note names the first, and the report should agree (QA).
	day := h.w.Date.Format(time.DateOnly)
	if old, ok := h.nb.Hazards[s]; ok && old.Date == day && why != destroyed && old.Why != destroyed &&
		old.Why != avoided && !slices.Contains(strings.Split(old.Why, ","), why) {
		why = old.Why + "," + why
	}
	h.nb.Hazards[s] = hazard{Why: why, Date: day}
	if why != avoided && h.at != s {
		// The arrival's display is still to come (if it came first,
		// h.at is s already): it shows the sector as the hurt left it.
		h.fresh = s
	}
}

// keepOut says why the helper won't go to a hazard.
func (h *helper) keepOut(s int) string {
	if h.nb.Hazards[s].Why == avoided || h.w.Avoids[s] {
		return fmt.Sprintf("Not going to %d: avoided.", s)
	}
	return fmt.Sprintf("Not going to %d: hurt there before.", s)
}

// hazardsReport lists the hazards remembered, by sector.
func (h *helper) hazardsReport() *Report {
	r := &Report{Title: "Hazards", Columns: []string{"Sector", "Why", "Since"}}
	for _, s := range h.hazardSectors() {
		z, ok := h.nb.Hazards[s]
		if !ok {
			z = hazard{Why: avoided} // the game's list, this call
		}
		r.Rows = append(r.Rows, fmt.Sprintf("%d\t%s\t%s", s, hazardWhy(z.Why), z.Date))
	}
	r.Rows = append(r.Rows, h.suspectRows()...)
	r.Rows = append(r.Rows, h.bustRows()...)
	r.Rows = append(r.Rows, h.avoidRows()...)
	return r
}

// bustRows lists the ports that busted the player: Sell-steal-move
// keeps out of them until the player forgets the bust (a corp mate's
// bust, say, or one that has blown over).
func (h *helper) bustRows() []string {
	var out []string
	for _, s := range h.bustedSectors() {
		out = append(out, fmt.Sprintf("%d\tbusted (SSM skips it)\t%s", s, h.w.BustedOn[s]))
	}
	return out
}

// avoidRows lists the sectors the player's notes fence off.
func (h *helper) avoidRows() []string {
	var out []string
	for _, s := range h.avoidSectors() {
		if _, ok := h.nb.Hazards[s]; !ok && !h.w.Avoids[s] { // listed once
			out = append(out, fmt.Sprintf("%d\tyour note: %s\t", s, h.nb.SectorNotes[s]))
		}
	}
	return out
}

func (h *helper) avoidSectors() []int {
	var out []int
	for s := range h.nb.SectorNotes {
		if h.avoidNote(s) {
			out = append(out, s)
		}
	}
	slices.Sort(out)
	return out
}

func (h *helper) bustedSectors() []int {
	var out []int
	for s, on := range h.w.Busted {
		if on {
			out = append(out, s)
		}
	}
	slices.Sort(out)
	return out
}

func (h *helper) hazardSectors() []int {
	var out []int
	for s := range h.nb.Hazards {
		out = append(out, s)
	}
	for s, on := range h.w.Avoids {
		if on && !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	slices.SortFunc(out, cmp.Compare)
	return out
}

func hazardWhy(why string) string {
	if strings.Contains(why, ",") {
		var out []string
		for _, w := range strings.Split(why, ",") {
			out = append(out, hazardWhy(w))
		}
		return strings.Join(out, ", ")
	}
	switch why {
	case "mine_hit":
		return "mines"
	case "attacked":
		return "fighters"
	case "quasar_blast":
		return "quasar cannon"
	}
	return why
}

// forget drops a hazard, at the player's word.
func (h *helper) forget(a string) error {
	s, err := strconv.Atoi(a)
	_, suspected := h.nb.Suspects[s]
	if err != nil || !h.hazard(s) && !suspected && !h.w.Busted[s] {
		return errors.New("Sector? One the Hazards report lists.")
	}
	delete(h.nb.Hazards, s)
	delete(h.nb.Suspects, s)
	// The game may still avoid it: a move there is then declined, and
	// marked again.
	delete(h.w.Avoids, s)
	delete(h.w.Busted, s)
	delete(h.w.BustedOn, s)
	if h.avoidNote(s) {
		delete(h.nb.SectorNotes, s) // the note was the hazard
	}
	h.setNote(done(fmt.Sprintf("Forgot %d.", s)))
	return nil
}
