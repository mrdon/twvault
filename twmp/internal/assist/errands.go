package assist

import (
	"cmp"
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
	earned(exp int) // experience a trade of the errand's earned
}

// end is how an errand ended: its note and the note's kind (View's
// NoteKind). The zero end means it goes on. reason, if set, says why in
// a word a script can test: ReasonLow, a port of a pair under a load
// or the "Stop at" percent.
type end struct {
	note, kind, reason string
	// routine: a move that went as asked, with nothing more to say
	// (View.NoteRoutine).
	routine bool
}

// ReasonLow is an end's reason when a pair's port ran low.
const ReasonLow = "low"

func done(note string) end    { return end{note: note, kind: NoteDone} }
func stopped(note string) end { return end{note: note, kind: NoteStopped} }
func fail(note string) end    { return end{note: note, kind: NoteFailed} }

// because is en with a reason.
func (en end) because(reason string) end { en.reason = reason; return en }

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
	exp     int // experience the ports awarded (assist.go counts it)
}

func (r *running) sent(id string)   { r.id = id }
func (r *running) waiting() string  { return r.id }
func (r *running) stop()            { r.stopped = true }
func (r *running) stopping() bool   { return r.stopped }
func (r *running) reserve() int     { return r.keep }
func (r *running) setReserve(n int) { r.keep = n }
func (*running) summary() string    { return "" }
func (r *running) earned(exp int)   { r.exp += exp }

// again is the last errand the player ran: its item and answers.
type again struct {
	id      string
	answers []string
	label   string
}

const (
	defaultRounds  = 30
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
	kind, rest, _ := strings.Cut(id, ":")
	var e errand
	var redo string // what Again would do, in the player's words
	switch kind {
	case "script", "draft", "ask", "change", "scriptsrc", "question", moreScriptsID:
		return h.chooseScript(kind, rest, answers)
	case "again":
		if h.again == nil {
			return nil, errors.New("Nothing to repeat.")
		}
		return h.choose(h.again.id, h.again.answers)
	case "stopat":
		n, err := h.stopAtAnswer(answer(answers, 0))
		if err != nil {
			return nil, err
		}
		h.nb.StopAt = &n
		h.setNote(done(fmt.Sprintf("Stop at %d%%.", n)))
		return nil, nil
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
			h.setNote(done("No hazards."))
		}
		return nil, nil
	case "forget":
		return nil, h.forget(answer(answers, 0))
	case "note":
		return nil, h.setSectorNote(answer(answers, 0), answer(answers, 1))
	case "ports":
		h.report = h.portsReport()
		if len(h.report.Rows) == 0 {
			h.report = nil
			h.setNote(done("No ports seen."))
		}
		return nil, nil
	case "tradepairs":
		h.report = h.tradingPairs()
		if len(h.report.Rows) == 0 {
			h.report = nil
			h.setNote(done("No trading pairs known."))
		}
		return nil, nil
	case "ssmpairs":
		h.report = h.ssmPairs()
		if len(h.report.Rows) == 0 {
			h.report = nil
			h.setNote(done("No SSM pairs known."))
		}
		return nil, nil
	case "deadends":
		h.report = h.deadEnds()
		if len(h.report.Rows) == 0 {
			h.report = nil
			h.setNote(done("No dead ends known."))
		}
		return nil, nil
	case "path":
		to, err := h.sector(answer(answers, 0))
		if err != nil {
			return nil, err
		}
		e := h.path(to)
		if e != nil && h.errand != nil {
			return nil, fmt.Errorf("No route to %d; plot it after this errand.", to)
		}
		if e != nil && (h.prompt != events.PromptCommand || h.typing != "") {
			// The computer can't plot from the middle of a trade.
			return nil, fmt.Errorf("No route to %d; finish trading to plot.", to)
		}
		return e, nil
	case "buyscanner":
		if _, ok := h.scannerItem(); !ok || h.prompt != events.PromptCommand {
			return nil, errors.New("Scanners are sold at the StarDock.")
		}
		return &buyScanner{}, nil
	case "autohaggle":
		if !h.atQuestion() {
			return nil, errors.New("The port isn't asking.")
		}
		mode := haggleExact
		if h.bestRefused {
			mode = "auto"
		}
		return &autoHaggle{mode: mode}, nil
	case "pair", "explore", "goto", "smartmove", "colonize", "trade", "tradeto", "probe", "probesweep", "bust", "ssm", "sellsteal", "attack", "deposit", "haul", "movecol", "buygear", "genesis":
		if h.wrecked {
			return nil, errors.New("Ship destroyed: helper off till your next call.")
		}
		if h.prompt != events.PromptCommand && !h.portableReady(kind) {
			return nil, errors.New("Finish trading first.")
		}
		if kind == h.pickedID() {
			h.picked = nil
		}
		if h.typing != "" {
			return nil, errors.New("Finish your answer (Enter) or erase it first.")
		}
	}
	if script := bundledItems[kind]; script != nil {
		b, label, err := script(h, rest, answers)
		if err != nil {
			return nil, err
		}
		e, redo = b, label
	} else if kind == "smartmove" {
		if h.noScannerKnown() {
			return nil, errors.New("Smart move scans ahead: it needs a long range scanner.")
		}
		n, err := h.sector(answer(answers, 0))
		if err != nil {
			return nil, err
		}
		if h.hazard(n) {
			return nil, errors.New(h.keepOut(n))
		}
		redo = fmt.Sprintf("Smart move to %d", n)
		e = bundled("smart_move", redo, map[string]any{"to": n}, nil, "")
		e.(*scriptErrand).goes = true
	} else {
		built, label, err := h.buildErrand(kind, rest, answers)
		if err != nil {
			return nil, err
		}
		e, redo = bundledFor(kind, "", built), label
		if kind == "goto" {
			e.(*scriptErrand).goes = true
		}
		if kind == "probe" {
			// Probes spend no turns: no Keep turns asked.
			h.again = &again{id: id, answers: answers, label: label}
			return e, nil
		}
	}
	// Every errand spends turns, and asks what to keep last.
	keep, err := h.keepAnswer(answer(answers, h.keepAt(kind, answers)))
	if err != nil {
		return nil, err
	}
	h.nb.Keep = keep
	e.setReserve(keep)
	h.again = &again{id: id, answers: answers, label: redo}
	return e, nil
}

// bundledItems are the menu items that run a bundled script of their
// own, by kind: each reads its answers into the script's.
var bundledItems = map[string]func(h *helper, rest string, answers []string) (*scriptErrand, string, error){
	"bust": func(h *helper, _ string, a []string) (*scriptErrand, string, error) { return h.bustErrand(a) },
	"ssm":  func(h *helper, _ string, a []string) (*scriptErrand, string, error) { return h.ssmErrand(a) },
	"sellsteal": func(h *helper, _ string, a []string) (*scriptErrand, string, error) {
		return h.sellStealErrand(a)
	},
	"attack":  func(h *helper, _ string, a []string) (*scriptErrand, string, error) { return h.attackErrand(a) },
	"deposit": (*helper).depositErrand,
	"haul":    (*helper).haulErrand,
	"movecol": (*helper).moveColonistsErrand,
	"buygear": (*helper).buyGearErrand,
	"genesis": (*helper).genesisErrand,
}

// buildErrand builds and checks one of the helper's errands from an
// item's answers (the menu's, or a script's library call's), and what
// Again would call it.
func (h *helper) buildErrand(kind, rest string, answers []string) (errand, string, error) {
	var e errand
	var redo string
	switch kind {
	case "pair":
		var a, b int
		if _, err := fmt.Sscanf(rest, "%d:%d", &a, &b); err != nil {
			return nil, "", errors.New("No such pair.")
		}
		p, ok := h.pairOf(a, b)
		if !ok {
			return nil, "", fmt.Errorf("%d and %d are no longer a pair you know.", a, b)
		}
		for _, s := range []int{p.Buy, p.Sell} {
			if h.hazard(s) {
				return nil, "", errors.New(h.keepOut(s))
			}
		}
		n, err := count(answer(answers, 0), h.lastCount(lastRounds, defaultRounds), "rounds")
		if err != nil {
			return nil, "", err
		}
		stopAt, err := h.stopAtAnswer(answer(answers, 1))
		if err != nil {
			return nil, "", err
		}
		if err := h.pairLowStart(p, stopAt); err != nil {
			return nil, "", err
		}
		mode := h.nb.haggleMode()
		if refusable(mode) && h.bestRefused {
			mode = "auto"
		}
		h.remember(lastRounds, n)
		e = &pairTrade{p: p, rounds: n, credits: h.w.Credits(), haggle: mode, stopAt: stopAt}
		redo = fmt.Sprintf("Pair %d ⇄ %d, %s", p.Buy, p.Sell, plural(n, "round"))
	case "trade", "tradeto":
		t, label, err := h.tradeErrand(kind, rest, answers)
		if err != nil {
			return nil, "", err
		}
		e, redo = t, label
	case "explore":
		// With no scanner the first answer says whether to go blind
		// (an older order put it second: Again replays either); anything
		// but yes, a missing answer too, is no. With the gear not known
		// yet, the first density scan finds out (scanDone).
		blind, at := false, 0
		for i := range 2 {
			if a := strings.ToLower(answer(answers, i)); a == "yes" || a == "no" {
				blind, at = a == "yes", 1-i // the sectors' answer: the other one
				break
			}
		}
		if h.noScannerKnown() && !blind {
			return nil, "", errors.New(noScannerNote)
		}
		n, err := count(answer(answers, at), h.lastCount(lastExplore, defaultExplore), "sectors")
		if err != nil {
			return nil, "", err
		}
		h.remember(lastExplore, n)
		e = &explore{want: n, blind: blind}
		redo = "Explore " + plural(n, "sector")
	case "goto":
		n, err := h.sector(answer(answers, 0))
		if err != nil {
			return nil, "", err
		}
		if h.hazard(n) {
			return nil, "", errors.New(h.keepOut(n))
		}
		e = &goTo{to: n}
		redo = fmt.Sprintf("Go to %d", n)
	case "probe":
		p, label, err := h.probeErrand(answers)
		if err != nil {
			return nil, "", err
		}
		e, redo = p, label
	case "colonize":
		c, err := h.colonize(rest, answers)
		if err != nil {
			return nil, "", err
		}
		e = c
		redo = fmt.Sprintf("Colonize %s, %s", c.name, plural(c.trips, "trip"))
	default:
		return nil, "", errors.New("Unknown command.")
	}
	return e, redo, nil
}

// keepAt is the index of an errand's "Keep turns" answer: its last
// question. Explore asks one more with no scanner (Yes or No), so its
// answers are read by what came (Again replays answers given either
// way).
func (h *helper) keepAt(kind string, answers []string) int {
	for i := range 2 {
		if a := strings.ToLower(answer(answers, i)); kind == "explore" && (a == "yes" || a == "no") {
			return 2
		}
	}
	if kind == "trade" && len(h.planTrade(h.w.Here).buys) == 0 {
		return 0 // Buy wasn't asked
	}
	return len(asksOf(kind)) - 1
}

// asksOf is how many questions each errand item asks, the turns to
// keep last (menu.go builds them).
func asksOf(kind string) []string {
	switch kind {
	case "colonize":
		return []string{"trips", "group", "keep"}
	case "trade":
		return []string{"buy", "keep"}
	case "tradeto":
		return []string{"keep"}
	case "pair":
		return []string{"count", "stopat", "keep"}
	case "bust":
		return []string{"until", "restock", "credits", "keep"}
	case "probesweep":
		return []string{"count", "sighting", "loss", "restock", "credits", "planet", "keep"}
	case "ssm", "sellsteal":
		return []string{"rounds", "divisor", "keep"}
	case "attack":
		return []string{"target", "fighters", "shields", "follows", "keep"}
	case "deposit":
		return []string{"credits", "keep"}
	case "haul":
		return []string{"product", "trips", "keep"}
	case "movecol":
		return []string{"source", "target", "trips", "keep"}
	case "buygear":
		return []string{"item", "count", "keep"}
	case "genesis":
		return []string{"name", "keep"}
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
		return 0, errors.New("Keep turns? 0 for none.")
	}
	return n, nil
}

// sector reads a sector number, within the universe when its size is
// known.
func (h *helper) sector(a string) (int, error) {
	n, err := strconv.Atoi(a)
	if err != nil || n < 1 || h.nb.Sectors > 0 && n > h.nb.Sectors {
		return 0, errors.New("Sector number?")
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
func failed(d *events.Done) string { return "Stopped: " + words(d) + "." }

// words says why an action failed, in the helper's own words from the
// done's reason and sectors, never the game's text.
func words(d *events.Done) string {
	why := map[string]string{
		events.ReasonNoTurns:     "out of turns",
		events.ReasonBlocked:     "blocked",
		events.ReasonNoPort:      "no port here",
		events.ReasonNoRoute:     "no route around hazards",
		events.ReasonBusted:      "busted",
		events.ReasonRefused:     "port refused",
		events.ReasonCredits:     "not enough credits",
		events.ReasonStopped:     "autopilot stopped short",
		events.ReasonUnexpected:  "unexpected prompt",
		events.ReasonWrongPrompt: "not at the command prompt",
		events.ReasonTimeout:     "it took too long",
		events.ReasonExited:      "the game exited",
		events.ReasonLockedOut:   "your ship was destroyed: the game keeps you out for now",
		events.ReasonAvoided:     "a sector on the way is marked to be avoided",
	}[d.Reason]
	switch {
	case d.Action == "plot" && d.Reason == events.ReasonNoRoute:
		why = "the game's computer finds no course around the sectors it avoids"
	case d.Action == "scan" && d.Reason == events.ReasonRefused:
		why = "no long range scanner for that scan"
	case why == "":
		why = cmp.Or(d.Reason, "it failed")
	}
	if (d.Reason == events.ReasonAvoided || d.Action == "buy" && d.Reason == events.ReasonRefused) && d.Error != "" {
		why = d.Error // the decoder's words: "sector 571 is marked to be avoided"
	}
	if d.Sector != nil && d.Reason == events.ReasonBlocked {
		why += fmt.Sprintf(" in %d", *d.Sector)
	}
	return why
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
