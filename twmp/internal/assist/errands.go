package assist

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/mrdon/twvault/internal/events"
)

// An errand is a run of named actions the player asked for: one at a
// time, each chosen from how the last one ended.
type errand interface {
	label() string    // what it is: "Pair trading 83 ⇄ 996"
	progress() string // how far along: "round 3 of 10, +8,400 cr"
	summary() string  // what it did, appended to how it ended: " 2 of 10 rounds, +800 cr."
	// next is the action to send after the last one ended with d (nil
	// at the start), or why the errand is over.
	next(h *helper, d *events.Done) (step, end)
	sent(id string)  // the next action went with this id
	waiting() string // the id of the action under way
	stop()           // the player asked to stop
	stopping() bool
	reserve() int // the turns to keep, 0 for none
	setReserve(n int)
}

// end is how an errand ended: its note and the note's kind (View's
// NoteKind). The zero end means it goes on.
type end struct{ note, kind string }

func done(note string) end    { return end{note, NoteDone} }
func stopped(note string) end { return end{note, NoteStopped} }
func fail(note string) end    { return end{note, NoteFailed} }

// step is a named action and its arguments (docs/events.md).
type step struct {
	action string
	args   map[string]any
}

// running is what every errand keeps.
type running struct {
	id      string
	stopped bool
	keep    int
}

func (r *running) sent(id string)   { r.id = id }
func (r *running) waiting() string  { return r.id }
func (r *running) stop()            { r.stopped = true }
func (r *running) stopping() bool   { return r.stopped }
func (r *running) reserve() int     { return r.keep }
func (r *running) setReserve(n int) { r.keep = n }
func (*running) summary() string    { return "" }

// again is the last errand the player ran: its item and answers.
type again struct {
	id      string
	answers []string
	label   string
}

const (
	defaultRounds  = 10
	defaultExplore = 5
	defaultTrips   = 3
	maxCount       = 999
	maxKeep        = 65535
)

// answer is the i'th answer, "" when not given.
func answer(answers []string, i int) string {
	if i < len(answers) {
		return strings.TrimSpace(answers[i])
	}
	return ""
}

// choose runs an item with the player's answers to its questions: an
// errand to step through, or (nil) a report or setting done at once.
func (h *helper) choose(id string, answers []string) (errand, error) {
	w := h.w
	kind, rest, _ := strings.Cut(id, ":")
	var e errand
	var redo string // what Again would do, in the player's words
	switch kind {
	case "again":
		if h.again == nil {
			return nil, errors.New("Nothing to run again yet.")
		}
		return h.choose(h.again.id, h.again.answers)
	case "haggle":
		a := strings.ToLower(answer(answers, 0))
		switch a {
		case "":
		case haggleBest, haggleQuick:
			h.nb.Haggle = a
		default:
			return nil, errors.New("Haggle best or quick?")
		}
		h.setNote(done("Haggle: " + h.nb.haggle() + "."))
		return nil, nil
	case "hazards":
		h.report = h.hazardsReport()
		if len(h.report.Rows) == 0 {
			h.report = nil
			h.setNote(done("No hazards remembered."))
		}
		return nil, nil
	case "forget":
		return nil, h.forget(answer(answers, 0))
	case "ports":
		h.report = h.portsReport()
		if len(h.report.Rows) == 0 {
			h.report = nil
			h.setNote(done("No ports seen yet."))
		}
		return nil, nil
	case "deadends":
		h.report = h.deadEnds()
		if len(h.report.Rows) == 0 {
			h.report = nil
			h.setNote(done("No dead ends among the sectors you've seen."))
		}
		return nil, nil
	case "path":
		to, err := h.sector(answer(answers, 0))
		if err != nil {
			return nil, err
		}
		return h.path(to), nil
	case "pair", "explore", "goto", "colonize":
		if h.wrecked {
			return nil, errors.New("Your ship was destroyed: the helper is off until your next call.")
		}
	}
	switch kind {
	case "pair":
		var a, b int
		if _, err := fmt.Sscanf(rest, "%d:%d", &a, &b); err != nil {
			return nil, errors.New("No such pair.")
		}
		p, ok := h.pairOf(a, b)
		if !ok {
			return nil, fmt.Errorf("%d and %d are no longer a pair you know.", a, b)
		}
		for _, s := range []int{p.Buy, p.Sell} {
			if h.hazard(s) {
				return nil, errors.New(h.keepOut(s))
			}
		}
		n, err := count(answer(answers, 0), defaultRounds, "rounds")
		if err != nil {
			return nil, err
		}
		mode := h.nb.haggleMode()
		if mode == "best" && h.bestRefused {
			mode = "auto"
		}
		e = &pairTrade{p: p, rounds: n, credits: w.Credits(), haggle: mode}
		redo = fmt.Sprintf("Pair trade %d ⇄ %d, %s", p.Buy, p.Sell, plural(n, "round"))
	case "explore":
		n, err := count(answer(answers, 0), defaultExplore, "sectors")
		if err != nil {
			return nil, err
		}
		e = &explore{want: n}
		redo = "Explore " + plural(n, "sector")
	case "goto":
		n, err := h.sector(answer(answers, 0))
		if err != nil {
			return nil, err
		}
		if h.hazard(n) {
			return nil, errors.New(h.keepOut(n))
		}
		e = &goTo{to: n}
		redo = fmt.Sprintf("Go to %d", n)
	case "colonize":
		c, err := h.colonize(rest, answers)
		if err != nil {
			return nil, err
		}
		e = c
		redo = fmt.Sprintf("Colonize %s, %s", c.name, plural(c.trips, "trip"))
	default:
		return nil, errors.New("Unknown command.")
	}
	// Every errand spends turns, and asks what to keep last.
	keep, err := h.keepAnswer(answer(answers, len(asksOf(kind))-1))
	if err != nil {
		return nil, err
	}
	h.nb.Keep = keep
	e.setReserve(keep)
	h.again = &again{id: id, answers: answers, label: redo}
	return e, nil
}

// asksOf is how many questions each errand item asks, the turns to
// keep last (menu.go builds them).
func asksOf(kind string) []string {
	switch kind {
	case "colonize":
		return []string{"trips", "group", "keep"}
	default:
		return []string{"count", "keep"}
	}
}

// keepAnswer reads a "Keep turns" answer: blank keeps the last.
func (h *helper) keepAnswer(a string) (int, error) {
	if a == "" {
		return h.nb.Keep, nil
	}
	n, err := strconv.Atoi(a)
	if err != nil || n < 0 || n > maxKeep {
		return 0, errors.New("How many turns to keep? 0 for none.")
	}
	return n, nil
}

// sector reads a sector number, within the universe when its size is
// known.
func (h *helper) sector(a string) (int, error) {
	n, err := strconv.Atoi(a)
	if err != nil || n < 1 || h.nb.Sectors > 0 && n > h.nb.Sectors {
		return 0, errors.New("Which sector? Give its number.")
	}
	return n, nil
}

// count reads a how-many answer: blank takes the default.
func count(answer string, def int, what string) (int, error) {
	answer = strings.TrimSpace(answer)
	if answer == "" {
		return def, nil
	}
	n, err := strconv.Atoi(answer)
	if err != nil || n < 1 || n > maxCount {
		return 0, fmt.Errorf("How many %s? 1 to %d.", what, maxCount)
	}
	return n, nil
}

// failed says why an action ended the errand, in the player's words.
func failed(d *events.Done) string {
	why := map[string]string{
		events.ReasonNoTurns:     "you're out of turns",
		events.ReasonBlocked:     "something stopped the ship",
		events.ReasonNoPort:      "there's no port here",
		events.ReasonNoRoute:     "no route around the sectors you avoid",
		events.ReasonBusted:      "busted",
		events.ReasonRefused:     "the port wouldn't trade",
		events.ReasonCredits:     "not enough credits",
		events.ReasonStopped:     "the autopilot stopped short",
		events.ReasonUnexpected:  "the game asked something unexpected",
		events.ReasonWrongPrompt: "the game isn't at its command prompt",
		events.ReasonTimeout:     "it took too long",
		events.ReasonExited:      "the game exited",
		events.ReasonAvoided:     "a sector on the way is marked to be avoided",
	}[d.Reason]
	if why == "" {
		why = d.Reason
	}
	if d.Reason == events.ReasonAvoided && d.Error != "" {
		why = d.Error // "sector 571 is marked to be avoided"
	}
	if d.Sector != nil && d.Reason == events.ReasonBlocked {
		why += fmt.Sprintf(" in sector %d", *d.Sector)
	}
	return "Stopped: " + why + "."
}

// signed formats credits with a sign and thousands separators.
func signed(n int64) string {
	s := "+"
	if n < 0 {
		s, n = "-", -n
	}
	digits := strconv.FormatInt(n, 10)
	var b strings.Builder
	for i, c := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	return s + b.String()
}
