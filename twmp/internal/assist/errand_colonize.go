package assist

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/world"
)

// colonize ferries colonists from Terra to one of the player's planets,
// trip after trip, into the production group they chose. It never
// jettisons or sells cargo to make room: holds full of other cargo end
// it.
type colonize struct {
	running
	sector, number int
	name           string
	group          string
	trips, trip    int
	colonists      int // left on the planet so far
	stage          int
	plotted        bool // a course was plotted to find a route (towards)
	// aboard: the colonists the ship carried at the start go to the
	// planet first, a leg that isn't one of the trips from Terra (a
	// partial load would otherwise go to Terra, or full holds end it).
	aboard bool
	// after is how it ends once the liftoff under way is done: an
	// errand never leaves the player on a planet.
	after end
}

// A trip's stages, each named for the action it sends.
const (
	toTerra = iota
	landTerra
	takeColonists
	toPlanet
	landPlanet
	leaveColonists
	liftOff
)

// colonize makes the errand for "colonize:<sector>:<number>:<name>".
func (h *helper) colonize(rest string, answers []string) (*colonize, error) {
	parts := strings.SplitN(rest, ":", 3)
	if len(parts) != 3 {
		return nil, errors.New("No such planet.")
	}
	sector, err1 := strconv.Atoi(parts[0])
	number, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil {
		return nil, errors.New("No such planet.")
	}
	p := h.own(sector, number, parts[2])
	if p == nil {
		return nil, fmt.Errorf("%s is no longer yours.", parts[2])
	}
	trips, err := count(answer(answers, 0), h.nb.trips(), "trips")
	if err != nil {
		return nil, err
	}
	group := h.nb.group()
	if a := answer(answers, 1); a != "" {
		var ok bool
		if group, ok = groupOf(a); !ok {
			return nil, errors.New("Work on Fuel Ore, Organics or Equipment?")
		}
	}
	h.nb.Trips, h.nb.Group = trips, group
	return &colonize{sector: p.Sector, number: p.Number, name: p.Name, group: group, trips: trips}, nil
}

// own finds one of the player's planets: by number, or by name for one
// made today (it has no number until landed on).
func (h *helper) own(sector, number int, name string) *world.Planet {
	for _, p := range h.w.Estate.Planets {
		if p.Sector == sector && (number > 0 && p.Number == number || p.Name == name) {
			return p
		}
	}
	return nil
}

func (e *colonize) label() string { return "Colonizing " + e.name }

func (e *colonize) progress() string {
	return fmt.Sprintf("trip %d of %d, %s colonists", min(e.trip+1, e.trips), e.trips, num(e.colonists))
}

func (e *colonize) summary() string {
	return fmt.Sprintf(" %s, %s colonists to %s.", plural(e.trip, "trip"), num(e.colonists), e.name)
}

func (e *colonize) next(h *helper, d *events.Done) (step, end) {
	w := h.w
	if d == nil && e.trip == 0 && h.self.Status.Colonists != nil && *h.self.Status.Colonists > 0 {
		e.stage, e.aboard = toPlanet, true
	}
	if d != nil {
		if !d.OK {
			switch e.stage {
			case takeColonists:
				return e.offTerra(h, fail(e.noTake(h, d)+e.summary()))
			case leaveColonists:
				return e.liftoff(fail(failed(d) + e.summary()))
			case liftOff:
				if e.after.note != "" {
					// Already ending: why it ended, not the liftoff's error.
					return step{}, e.after
				}
			}
			return step{}, fail(failed(d) + e.summary())
		}
		switch e.stage {
		case takeColonists:
			if moved(d, "take") == 0 { // Terra lifts off by itself
				return e.offTerra(h, fail(e.noTake(h, d)+e.summary()))
			}
		case landPlanet:
			if h.own(e.sector, e.number, e.name) == nil {
				return e.liftoff(fail(e.name + " is no longer yours." + e.summary()))
			}
		case leaveColonists:
			e.colonists += moved(d, "leave")
		case liftOff:
			if e.after.note != "" {
				return step{}, e.after
			}
			if e.aboard {
				e.aboard = false // the colonists aboard: not a trip
			} else {
				e.trip++
			}
		}
		// On the way (a warp at a time, or a plot) the stage holds until
		// the ship is there: the stage's own step sees it arrive.
		if e.stage != toTerra && e.stage != toPlanet {
			e.stage = (e.stage + 1) % (liftOff + 1)
		}
	}
	// Stop and the end of the trips are taken only where the ship is at
	// the command prompt, so the player gets the game back there.
	switch e.stage {
	case toTerra, landTerra, toPlanet, landPlanet:
		if e.stopped {
			return step{}, stopped("Stopped." + e.summary())
		}
	}
	switch e.stage {
	case toTerra:
		if e.trip >= e.trips {
			return step{}, done("Done." + e.summary())
		}
		if emptyHolds(h.self) == 0 {
			return step{}, fail("Stopped: no empty holds for colonists." + e.summary())
		}
		if w.Here != terra {
			return h.towards(terra, &e.plotted)
		}
		e.stage = landTerra
		fallthrough
	case landTerra:
		return step{"land", map[string]any{}}, end{}
	case takeColonists:
		return step{"planet", map[string]any{"take": map[string]any{"colonists": "max"}}}, end{}
	case toPlanet:
		if w.Here != e.sector {
			return h.towards(e.sector, &e.plotted)
		}
		e.stage = landPlanet
		fallthrough
	case landPlanet:
		if p := h.own(e.sector, e.number, e.name); p != nil && p.Number > 0 {
			e.number = p.Number
			return step{"land", map[string]any{"planet": p.Number}}, end{}
		}
		return step{"land", map[string]any{"name": e.name}}, end{}
	case leaveColonists:
		return step{"planet", map[string]any{"leave": map[string]any{"colonists": map[string]any{e.group: "all"}}}}, end{}
	}
	return step{"liftoff", map[string]any{}}, end{}
}

// noTake says why Terra gave no colonists: the game's words when it
// said why, else what the ship's holds show.
func (e *colonize) noTake(h *helper, d *events.Done) string {
	switch {
	case d.Error != "":
		return "Stopped: Terra gave no colonists: " + strings.TrimSuffix(d.Error, ".") + "."
	case emptyHolds(h.self) == 0:
		return "Stopped: no empty holds for colonists."
	case !d.OK && d.Reason != events.ReasonRefused:
		return failed(d)
	}
	return "Stopped: Terra gave no colonists."
}

// offTerra ends with note, lifting off first unless Terra already did
// (a liftoff then would fail, and its error hide the reason).
func (e *colonize) offTerra(h *helper, note end) (step, end) {
	if h.prompt == events.PromptCommand {
		return step{}, note
	}
	return e.liftoff(note)
}

// liftoff leaves the planet, then ends with note.
func (e *colonize) liftoff(note end) (step, end) {
	e.stage, e.after = liftOff, note
	return step{"liftoff", map[string]any{}}, end{}
}

// moved is the colonists a planet action moved on one side.
func moved(d *events.Done, side string) int {
	n := 0
	for _, m := range d.Moved {
		if m.Product == "colonists" && m.Side == side {
			n += m.Count
		}
	}
	return n
}

// emptyHolds is the holds free for colonists, -1 if unknown.
func emptyHolds(w *world.World) int {
	s := w.Status
	if s.Holds != nil {
		n := *s.Holds - w.Cargo("fuel_ore") - w.Cargo("organics") - w.Cargo("equipment")
		if s.Colonists != nil {
			n -= *s.Colonists
		}
		return max(n, 0)
	}
	if s.HoldsEmpty != nil {
		return *s.HoldsEmpty
	}
	return -1
}
