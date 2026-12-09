package assist

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/internal/log"
)

// Options are what a call's helper offers beyond the built-in errands.
type Options struct {
	// Scripts are the player's own scripts; nil: none.
	Scripts Scripts
	// Writer drafts a script from a goal, with the player's own model
	// key; nil (no key) hides the Ask item.
	Writer Writer
	// Today is the game's date when the call starts: the host's plus
	// the universe's day offset (fast forward runs its calendar ahead).
	// Zero: the host's.
	Today time.Time
}

// Scripts keeps a player's scripts (they are the player's, in every
// game). List returns the source of each; Save stores a new one and
// returns its ID.
type Scripts interface {
	List(ctx context.Context) ([]StoredScript, error)
	Save(ctx context.Context, sc *Script) (string, error)
}

// StoredScript is a script as kept: its ID and source.
type StoredScript struct {
	ID     string
	Source string
}

// Writer writes a script for a goal in the player's words. It gets the
// goal and ScriptAPI only, never game state or game text, so nothing in
// the game can steer it. The script it returns must parse.
type Writer interface {
	Write(ctx context.Context, goal string) (string, error)
}

const (
	writeTimeout = 3 * time.Minute
	saveTimeout  = 10 * time.Second
	// maxScriptKeys is how many scripts get a menu key; the rest are
	// listed (a front end can still run them by ID).
	maxScriptKeys = 6
	askKey        = "Y"
	maxGoal       = 2000
)

// loadScripts reads the player's scripts; one that no longer parses is
// left out of the menu (its page says why).
func (h *helper) loadScripts(ctx context.Context) {
	if h.opts.Scripts == nil {
		return
	}
	list, err := h.opts.Scripts.List(ctx)
	if err != nil {
		log.Error("assist: load scripts", "err", err)
		return
	}
	h.scripts = nil
	for _, s := range list {
		sc, err := ParseScript(s.Source)
		if err != nil {
			continue
		}
		sc.ID = s.ID
		h.scripts = append(h.scripts, sc)
	}
}

// holds says whether a script's condition holds now: where the ship
// is and the prompt the game waits at. Nothing travels to make it so.
func (h *helper) holds(sc *Script) bool {
	if len(sc.Sectors) > 0 && !slices.Contains(sc.Sectors, h.w.Here) {
		return false
	}
	if sc.When == WhenPlanet {
		return h.onOwnPlanet()
	}
	if h.prompt != events.PromptCommand || h.w.Here == 0 {
		return false
	}
	switch sc.When {
	case WhenPort:
		v := h.sectorView(h.w.Here)
		return v != nil && v.Port != nil && !v.PortDestroyed && v.Port.Trade != ""
	case WhenStardock:
		return h.w.Here == h.w.StarDock()
	}
	return true
}

// onOwnPlanet: landed on one of the player's own planets.
func (h *helper) onOwnPlanet() bool {
	return h.start && h.prompt == events.PromptPlanet && h.w.Landed() != nil && !h.wrecked
}

// planetReady: the game waits on the player's own planet and a script
// can run there (only scripts run from a planet's prompt).
func (h *helper) planetReady() bool {
	if h.errand != nil || !h.onOwnPlanet() {
		return false
	}
	return slices.ContainsFunc(h.scripts, h.holds) || h.draft != nil && h.holds(h.draft)
}

// scriptItems are the Scripts section: the scripts whose condition
// holds, the draft the model wrote, and Ask while a key is set.
func (h *helper) scriptItems() []Item {
	keys := listKeys()
	slices.Reverse(keys) // from the end, so pairs keep the first letters
	keys = keys[:maxScriptKeys]
	key := func() string {
		if len(keys) == 0 {
			return ""
		}
		k := keys[0]
		keys = keys[1:]
		return k
	}
	var items []Item
	// Every script can be read, here or not, the helper's own too: the
	// player should know what one does before it runs, and after.
	var names []string
	for _, sc := range h.readable() {
		names = append(names, readName(sc))
	}
	read := &Item{ID: "scriptsrc", Key: key(), Label: "Read a script", More: "Show a script's source.",
		Asks: []Ask{{Prompt: "Script", Default: names[0], Choices: names}}}
	if d := h.draft; d != nil {
		if h.holds(d) {
			items = append(items, h.scriptItem("draft:run", "Run draft: "+d.Name, d, key()))
		}
		items = append(items,
			Item{ID: "draft:show", Key: askKey, Label: "Show draft", More: "The script the model wrote, to read before you run or save it."},
			Item{ID: "draft:save", Key: key(), Label: "Save draft", More: "Keep it with your scripts, in every game."},
			Item{ID: "draft:discard", Key: key(), Label: "Discard draft"})
	} else if h.opts.Writer != nil && h.prompt == events.PromptCommand {
		items = append(items, Item{ID: "ask", Key: askKey, Label: "Ask for a script", Detail: "Claude",
			More: "Describe what to automate; Claude writes a script with your API key. You read it before it runs.",
			Asks: []Ask{{Prompt: "Goal", More: "What the script should do, in your words."}}})
	}
	for _, sc := range h.scripts {
		if h.holds(sc) {
			items = append(items, h.scriptItem("script:"+sc.ID, sc.Name, sc, key()))
		}
	}
	return append(items, *read)
}

func (h *helper) scriptItem(id, label string, sc *Script, key string) Item {
	var asks []Ask
	for _, a := range sc.Asks {
		asks = append(asks, Ask{Prompt: a.Prompt, Default: h.askDefault(sc, a), Choices: a.Choices})
	}
	more := strings.TrimSpace(sc.Description + " Read a script shows its source.")
	return Item{ID: id, Key: key, Label: label, More: more, Asks: append(asks, h.keepAsk())}
}

// chooseScript runs the Scripts section's items (choose's kinds
// "script", "draft" and "ask").
func (h *helper) chooseScript(kind, rest string, answers []string) (errand, error) {
	switch {
	case kind == "ask":
		return nil, h.ask(answer(answers, 0))
	case kind == "draft" && rest == "show":
		if h.draft == nil {
			return nil, errors.New("No draft.")
		}
		h.report = draftReport(h.draft)
		return nil, nil
	case kind == "scriptsrc":
		name := answer(answers, 0)
		all := h.readable()
		i := slices.IndexFunc(all, func(s *Script) bool { return strings.EqualFold(readName(s), name) })
		if i < 0 {
			return nil, errors.New("No such script.")
		}
		h.report = sourceReport("Script: "+readName(all[i]), all[i])
		return nil, nil
	case kind == "draft" && rest == "discard":
		h.draft = nil
		h.setNote(done("Draft discarded."))
		return nil, nil
	case kind == "draft" && rest == "save":
		return nil, h.saveDraft()
	}
	var sc *Script
	if kind == "draft" && rest == "run" {
		sc = h.draft
	} else if i := slices.IndexFunc(h.scripts, func(s *Script) bool { return s.ID == rest }); i >= 0 {
		sc = h.scripts[i]
	}
	switch {
	case sc == nil:
		return nil, errors.New("No such script.")
	case h.wrecked:
		return nil, errors.New("Ship destroyed: helper off till your next call.")
	case h.typing != "":
		return nil, errors.New("Finish your answer (Enter) or erase it first.")
	case !h.holds(sc):
		return nil, fmt.Errorf("%s runs %s.", sc.Name, whereWords(sc.When))
	}
	args, got, err := sc.answers(answers, func(a ScriptAsk) string { return h.askDefault(sc, a) })
	if err != nil {
		return nil, err
	}
	keep, err := h.keepAnswer(answer(answers, len(sc.Asks)))
	if err != nil {
		return nil, err
	}
	h.nb.Keep = keep
	for i, a := range sc.Asks {
		if a.Remember && sc.ID != "" {
			h.remember(scriptAskKey(sc, a), got[i])
		}
	}
	e := newScriptErrand(sc, args)
	e.setReserve(keep)
	if sc.ID != "" {
		h.again = &again{id: "script:" + sc.ID, answers: answers, label: sc.Name}
	}
	log.Info("assist: script", "name", sc.Name, "sha256", sc.Hash)
	return e, nil
}

// readable is every script the player can read: theirs, then the
// helper's own.
func (h *helper) readable() []*Script { return append(slices.Clone(h.scripts), Bundled()...) }

// readName is a script's name to pick it by: the helper's own are
// marked, so a player's of the same name doesn't hide one.
func readName(sc *Script) string {
	if sc.Builtin {
		return sc.Name + " (built in)"
	}
	return sc.Name
}

// askDefault is a script ask's default: the player's last answer, for
// a saved script's remembered asks.
func (h *helper) askDefault(sc *Script, a ScriptAsk) string {
	if !a.Remember || sc.ID == "" {
		return a.Default
	}
	return h.lastOr(scriptAskKey(sc, a), a.Default)
}

func scriptAskKey(sc *Script, a ScriptAsk) string { return "script:" + sc.ID + ":" + a.ID }

func whereWords(when string) string {
	switch when {
	case WhenPort:
		return "at a port's sector, from the command prompt"
	case WhenStardock:
		return "at the StarDock, from the command prompt"
	case WhenPlanet:
		return "landed on one of your planets"
	}
	return "from the command prompt"
}

// ask has the model draft a script, off the helper's goroutine; the
// draft comes back through later.
func (h *helper) ask(goal string) error {
	goal = strings.TrimSpace(goal)
	switch {
	case h.opts.Writer == nil:
		return errors.New("Set your Claude API key on your account page first.")
	case h.drafting:
		return errors.New("Already writing one.")
	case goal == "":
		return errors.New("What should the script do?")
	case len(goal) > maxGoal:
		return fmt.Errorf("Keep the goal under %d characters.", maxGoal)
	}
	h.drafting = true
	h.setNote(done("Writing a script…"))
	w, ctx := h.opts.Writer, h.ctx
	go func() {
		ctx, cancel := context.WithTimeout(ctx, writeTimeout)
		defer cancel()
		src, err := w.Write(ctx, goal)
		var sc *Script
		if err == nil {
			sc, err = ParseScript(src)
		}
		h.later(func(h *helper) {
			h.drafting = false
			if err != nil {
				h.setNote(fail("No script: " + err.Error()))
				return
			}
			h.draft = sc
			// Shown at once: never run unseen.
			h.report = draftReport(sc)
			h.setNote(done("Draft ready: read it, then Run or Save it."))
		})
	}()
	return nil
}

func (h *helper) saveDraft() error {
	d := h.draft
	switch {
	case d == nil:
		return errors.New("No draft.")
	case h.opts.Scripts == nil:
		return errors.New("Scripts can't be saved here.")
	case h.saving:
		return errors.New("Already saving it.")
	}
	h.saving = true
	st, ctx := h.opts.Scripts, h.ctx
	go func() {
		ctx, cancel := context.WithTimeout(ctx, saveTimeout)
		defer cancel()
		id, err := st.Save(ctx, d)
		h.later(func(h *helper) {
			h.saving = false
			if err != nil {
				log.Error("assist: save script", "err", err)
				h.setNote(fail("Couldn't save it. Try again."))
				return
			}
			saved := *d
			saved.ID = id
			h.scripts = append(h.scripts, &saved)
			if h.draft == d {
				h.draft = nil
			}
			h.setNote(done("Saved " + d.Name + "."))
		})
	}()
	return nil
}

// later runs f on the helper's goroutine: how work done elsewhere (the
// model, the database) comes back without a lock.
func (h *helper) later(f func(*helper)) {
	select {
	case h.laters <- f:
	case <-h.ctx.Done():
	}
}

func draftReport(sc *Script) *Report {
	return sourceReport("Draft: "+sc.Name+" (Run it? Save it?)", sc)
}

// sourceReport shows a script's source, a line a row.
func sourceReport(title string, sc *Script) *Report {
	return &Report{Title: title, Rows: strings.Split(strings.TrimRight(sc.Source, "\n"), "\n")}
}
