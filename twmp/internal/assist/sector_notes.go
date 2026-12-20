package assist

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// Sector notes: the player's own words on a sector ("Ferrengal",
// "avoid: Pirate Pete's mines"), kept in the notebook for good. They
// show on arrival and in the reports that list sectors. A note that
// starts with "avoid" is also a hazard: routes keep out, the Hazards
// report lists it, and Forget hazard drops it, as with any other.

// maxNotesShown is how many notes the item's More lists, nearest first:
// the list is there to jog the memory, not to be a report.
const maxNotesShown = 12

// sectorNote is the player's note on a sector, "" if none.
func (h *helper) sectorNote(s int) string { return h.nb.SectorNotes[s] }

// avoidNote says whether the player's note fences a sector off.
func (h *helper) avoidNote(s int) bool {
	return strings.HasPrefix(strings.ToLower(h.nb.SectorNotes[s]), "avoid")
}

func (h *helper) noteItem() Item {
	more := "Your own note on a sector: it shows when you arrive and in the reports. " +
		"Start it with \"avoid\" to keep the helper's routes out. A blank note removes it."
	if list := h.notesList(); list != "" {
		more += " Your notes: " + list + "."
	}
	return Item{ID: "note", Key: "N", Label: "Note sector", More: more,
		Asks: []Ask{{Prompt: "Sector", Default: fmt.Sprint(h.w.Here)}, {Prompt: "Note"}}}
}

// notesList is the notes, nearest first, for the item's More.
func (h *helper) notesList() string {
	hops := h.hopsFrom(h.w.Here)
	var ss []int
	for s := range h.nb.SectorNotes {
		ss = append(ss, s)
	}
	slices.SortFunc(ss, func(a, b int) int {
		return cmp.Or(cmp.Compare(hopsTo(hops, a), hopsTo(hops, b)), cmp.Compare(a, b))
	})
	var out []string
	for _, s := range ss[:min(len(ss), maxNotesShown)] {
		out = append(out, fmt.Sprintf("%d %s", s, h.nb.SectorNotes[s]))
	}
	if len(ss) > maxNotesShown {
		out = append(out, fmt.Sprintf("and %d more", len(ss)-maxNotesShown))
	}
	return strings.Join(out, "; ")
}

// setSectorNote is the "note" item's answers: a sector and its note.
func (h *helper) setSectorNote(sector, note string) error {
	s, err := strconv.Atoi(sector)
	if err != nil || s < 1 || h.nb.Sectors > 0 && s > h.nb.Sectors {
		return errors.New("Sector? A sector number.")
	}
	note = strings.Join(strings.Fields(note), " ")
	if note == "" {
		if _, ok := h.nb.SectorNotes[s]; !ok {
			return fmt.Errorf("No note on %d to remove.", s)
		}
		delete(h.nb.SectorNotes, s)
		h.setNote(done(fmt.Sprintf("Removed the note on %d.", s)))
		return nil
	}
	if h.nb.SectorNotes == nil {
		h.nb.SectorNotes = map[int]string{}
	}
	h.nb.SectorNotes[s] = note
	h.setNote(done(fmt.Sprintf("Noted %d: %s", s, note)))
	return nil
}

// noteOnArrival shows a sector's note once on arriving there by hand.
// An errand passing through says nothing (its own notes say what it is
// doing); where it ends, finish adds the note to its last (arrivalNote).
func (h *helper) noteOnArrival() {
	if h.errand != nil || h.w.Here == h.noted {
		return
	}
	s := h.w.Here
	h.noted = s // as arrivalNote: once per arrival
	if n := h.arrivalText(s, true); n != "" {
		h.setNote(done(fmt.Sprintf("Sector %d: %s", s, n)))
	}
}

// arrivalNote adds the note of the sector the ship is in to text, once
// per arrival. warn adds a busted port's warning: to a move's end, not
// to a bust's or a script's output.
func (h *helper) arrivalNote(text string, warn bool) string {
	s := h.w.Here
	if s == h.noted {
		return text
	}
	h.noted = s
	n := h.arrivalText(s, warn)
	if n == "" {
		return text
	}
	return strings.TrimSpace(text + fmt.Sprintf(" Sector %d: %s", s, n))
}

// arrivalText is what to say on arriving in s: its note, and with warn,
// that its port busted the player. The port keeps who it last caught:
// a steal or rob there busts them outright, so say so before they type
// one (SSM skips the port; a script's steal is refused). A game with
// the last-steal backport busts them likewise where they last thieved
// this call.
func (h *helper) arrivalText(s int, warn bool) string {
	n := h.sectorNote(s)
	switch {
	case !warn:
	case h.w.Busted[s]:
		n = strings.TrimPrefix(n+"; "+bustedHere, "; ")
	case s != 0 && h.guarded() == s:
		n = strings.TrimPrefix(n+"; "+stoleHere, "; ")
	}
	return n
}

// bustedHere is the warning at a port that busted the player.
const bustedHere = "busted here, a steal or rob is a sure bust"

// withNote adds a sector's note to a report cell.
func (h *helper) withNote(cell string, s int) string {
	n := h.sectorNote(s)
	if n == "" {
		return cell
	}
	if cell == "" {
		return n
	}
	return cell + "; " + n
}
