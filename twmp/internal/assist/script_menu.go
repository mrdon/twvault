package assist

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/canonical/starlark/starlark"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/internal/tw103d/fixes"
)

// Options are what a call's helper offers beyond the built-in errands.
type Options struct {
	// OnPanic, if not nil, hears of each distinct panic the helper
	// recovered from (rescue.go), with its stack: the web app files it
	// as feedback for an agent to fix.
	OnPanic func(where string, p any, stack []byte)
	// Scripts are the player's own scripts; nil: none.
	Scripts Scripts
	// Writer drafts a script from a goal, with the player's own model
	// key; nil (no key) hides the Ask item.
	Writer Writer
	// Answerer answers questions about the game on the same key; nil
	// hides "Ask about the game".
	Answerer Answerer
	// Today is the game's date when the call starts: the host's plus
	// the universe's day offset (fast forward runs its calendar ahead).
	// Zero: the host's.
	Today time.Time
	// Regrowth is how fast the game's ports regrow (its settings): the
	// stock forecasts and "retry in" days use it. Zero: 1.03d's.
	Regrowth fixes.PortRegen
	// LastSteal: the game has 2.0's memory of the last steal
	// (fixes.LastSteal), so a steal or rob where the player last
	// thieved this call is a sure bust (last_steal.go).
	LastSteal bool
	// Stars keeps the items the player starred (stars.go); nil: the
	// defaults, and changes last the call.
	Stars Stars
	// Game reads the game's public record (game_view.go): its win
	// rules, day and result, rankings, news and the Daily Log's
	// bulletins, as its pages show every member. nil: none (the
	// victory and rivals trader tools say so).
	Game GameRecord
}

// Scripts keeps a player's scripts (they are the player's, in every
// game). List returns the source of each. Save stores a script with the
// conversation that wrote it: a new one (id ""), returning its ID, or
// in place of script id's source. Session is a script's conversation.
type Scripts interface {
	List(ctx context.Context) ([]StoredScript, error)
	Save(ctx context.Context, sc *Script, id string, session []Exchange) (string, error)
	Session(ctx context.Context, id string) ([]Exchange, error)
}

// StoredScript is a script as kept: its ID and source.
type StoredScript struct {
	ID     string
	Source string
}

// Writer writes a script with the model. It gets the player's words,
// ScriptAPI and, in a game, view (nil with none) to read the player's
// own trader data while drafting; never game text, so nothing in the
// game can steer it. With no history it writes a new script for ask;
// else it changes the last script in history as ask says, the
// conversation so far sent along. The script it returns parses;
// Warnings are what Lint still finds.
type Writer interface {
	Write(ctx context.Context, history []Exchange, ask string, view TraderView) (Exchange, error)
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
	pk := &picks{h: h} // the planets, found once for every script's picks
	if d := h.draft; d != nil {
		if h.runnable(d.sc) {
			items = append(items, h.scriptItem("draft:run", "Run draft: "+d.sc.Name, d.sc, key(), pk))
		}
		save := Item{ID: "draft:save", Key: key(), Label: "Save draft", More: "Keep it with your scripts, in every game."}
		if d.of != "" {
			save.More = "Save it over the script it changes; the old version stays in its history."
		}
		items = append(items,
			Item{ID: "draft:show", Key: askKey, Label: "Show draft", More: "The script the model wrote, to read before you run or save it."},
			Item{ID: "draft:change", Key: key(), Label: "Change draft", Detail: "Claude",
				More: "Tell Claude what to change; it edits this draft, knowing what you asked before.", Submit: "Change",
				Asks: []Ask{{Prompt: "Change", More: "What to change, in your words.", Long: true}}},
			save, Item{ID: "draft:discard", Key: key(), Label: "Discard draft"})
	} else if h.opts.Writer != nil {
		// Writing sends the game nothing: offered wherever the player is.
		items = append(items, Item{ID: "ask", Key: askKey, Label: "New script", Detail: "Claude",
			More: "Describe what to automate; Claude writes it, and you read it before it runs.", Submit: "Write",
			Asks: []Ask{{Prompt: "Goal", More: "What the script should do, in your words.", Long: true}}})
		if len(h.scripts) > 0 {
			var names []string
			def := ""
			for _, sc := range h.scripts {
				names = append(names, sc.Name)
				if sc.ID == h.read.id {
					def = sc.Name
				}
			}
			more := "Tell Claude what to change in one of your scripts; it knows what you asked before. You try the new version before saving it."
			if def == "" {
				def = names[0]
			} else if len(h.read.asks) > 0 {
				// The script just read: what wrote it, so the player
				// picks up where they left off.
				more = "You asked before: " + strings.Join(h.read.asks, " · ")
			}
			items = append(items, Item{ID: "change", Key: key(), Label: "Change a script", Detail: "Claude", More: more, Submit: "Change",
				Asks: []Ask{{Prompt: "Script", Default: def, Choices: names}, {Prompt: "Change", More: "What to change, in your words.", Long: true}}})
		}
	}
	items = append(items, h.questionItem()...)
	for _, sc := range h.scripts {
		if h.holds(sc) {
			items = append(items, h.scriptItem("script:"+sc.ID, sc.Name, sc, key(), pk))
		}
	}
	return append(items, h.moreItems(pk, key, items)...)
}

// writeItems are the Scripts section's items that send the game
// nothing (Ask, Change, the draft but Run), for where nothing may run.
func (h *helper) writeItems() []Item {
	return slices.DeleteFunc(h.scriptItems(), func(it Item) bool {
		return it.ID == "draft:run" || strings.HasPrefix(it.ID, "script:") || it.ID == moreScriptsID || portable[it.ID].file != ""
	})
}

// readItem is Reports' Scripts: any script's source, here or not, the
// helper's own too, so the player knows what one does before it runs.
func (h *helper) readItem() Item {
	var names []string
	for _, sc := range h.readable() {
		names = append(names, readName(sc))
	}
	return Item{ID: "scriptsrc", Key: "S", Label: "Scripts", More: "Show a script's source.",
		Asks: []Ask{{Prompt: "Script", Default: names[0], Choices: names}}}
}

func (h *helper) scriptItem(id, label string, sc *Script, key string, pk *picks) Item {
	var asks []Ask
	for _, a := range sc.Asks {
		asks = append(asks, pk.offer(sc, a))
	}
	more := strings.TrimSpace(sc.Description + " Reports › Scripts shows its source.")
	it := Item{ID: id, Key: key, Label: label, More: more, Asks: append(asks, h.keepAsk())}
	if miss := pk.lacking(sc); miss != "" {
		// Listed all the same: a script that vanished from the menu
		// would puzzle the player more than one that says why.
		it.Detail = miss
		it.More = strings.TrimSpace(sc.Description + " The helper knows your planets from their displays: land on one to add it.")
	}
	return it
}

// scriptArgs reads a script's answers into main's, and remembers them
// (a saved or bundled script's): a planet pick by its key.
func (h *helper) scriptArgs(sc *Script, answers []string) (*starlark.Dict, error) {
	pk := &picks{h: h}
	if miss := pk.lacking(sc); miss != "" {
		return nil, fmt.Errorf("%s needs one of your planets (%s): land on one first.", sc.Name, miss)
	}
	args, got, err := sc.answers(answers, func(a ScriptAsk) Ask { return pk.offer(sc, a) }, pk.pick)
	if err != nil {
		return nil, err
	}
	for i, a := range sc.Asks {
		if a.Remember && sc.ID != "" {
			h.remember(scriptAskKey(sc, a), got[i])
		}
	}
	return args, nil
}

// chooseScript runs the Scripts section's items (choose's kinds
// "script", "draft" and "ask").
func (h *helper) chooseScript(kind, rest string, answers []string) (errand, error) {
	switch {
	case kind == "ask":
		return nil, h.ask(answer(answers, 0))
	case kind == "question":
		return nil, h.askGame(answer(answers, 0))
	case kind == "change":
		name := answer(answers, 0)
		i := slices.IndexFunc(h.scripts, func(s *Script) bool { return strings.EqualFold(s.Name, name) })
		if i < 0 {
			return nil, errors.New("No such script.")
		}
		return nil, h.change(h.scripts[i].ID, answer(answers, 1))
	case kind == "draft" && rest == "change":
		return nil, h.change("", answer(answers, 0))
	case kind == "draft" && rest == "show":
		if h.draft == nil {
			return nil, errors.New("No draft.")
		}
		h.report = h.draftReport(h.draft)
		return nil, nil
	case kind == "scriptsrc":
		name := answer(answers, 0)
		all := h.readable()
		i := slices.IndexFunc(all, func(s *Script) bool { return strings.EqualFold(readName(s), name) })
		if i < 0 {
			return nil, errors.New("No such script.")
		}
		h.readScript(all[i])
		return nil, nil
	case kind == "draft" && rest == "discard":
		h.draft, h.queued = nil, nil
		h.setNote(done("Draft discarded."))
		return nil, nil
	case kind == "draft" && rest == "save":
		return nil, h.saveDraft()
	case kind == moreScriptsID:
		return nil, h.chooseMore(answers)
	}
	var sc *Script
	if kind == "draft" && rest == "run" && h.draft != nil {
		sc = h.draft.sc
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
	case !h.runnable(sc):
		return nil, fmt.Errorf("%s runs %s.", sc.Name, whereWords(sc))
	}
	h.picked = nil
	keep, err := h.keepAnswer(answer(answers, len(sc.Asks)))
	if err != nil {
		return nil, err
	}
	args, err := h.scriptArgs(sc, answers)
	if err != nil {
		return nil, err
	}
	h.nb.Keep = keep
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

func whereWords(sc *Script) string {
	var w string
	switch sc.When {
	case WhenPort:
		w = "at a port's sector, from the command prompt"
	case WhenStardock:
		w = "at the StarDock, from the command prompt"
	case WhenPlanet:
		w = "landed on one of your planets"
	default:
		w = "from the command prompt"
	}
	var also []string
	for _, p := range sc.RunsFrom {
		if p != sc.mainPrompt() {
			also = append(also, promptWords(p))
		}
	}
	if len(also) > 0 {
		w += " (or the " + strings.Join(also, ", ") + ")"
	}
	return w
}

// sourceReport shows a script's source, a line a row.
func sourceReport(title string, sc *Script) *Report {
	return &Report{Title: title, Rows: strings.Split(strings.TrimRight(sc.Source, "\n"), "\n"), Code: true}
}

// read is the player's own script last shown in Reports › Scripts, and
// the asks that wrote it, for Change a script to start from.
type read struct {
	id   string
	asks []string
}

// readScript shows a script's source. The player's own gets a Change
// button, and the conversation that wrote it is read (off the
// helper's goroutine) and put above the source.
func (h *helper) readScript(sc *Script) {
	r := sourceReport("Script: "+readName(sc), sc)
	h.report = r
	if sc.ID == "" || h.opts.Scripts == nil {
		return
	}
	if h.opts.Writer != nil {
		r.Items = []string{"change"}
	}
	h.read = read{id: sc.ID}
	st, ctx, id := h.opts.Scripts, h.ctx, sc.ID
	go func() {
		defer h.rescue("script session", nil)
		ctx, cancel := context.WithTimeout(ctx, saveTimeout)
		defer cancel()
		session, err := st.Session(ctx, id)
		h.later(func(h *helper) {
			if err != nil || len(session) == 0 || h.read.id != id {
				return
			}
			h.read.asks = sessionAsks(session)
			if h.report == r {
				nr := *r
				nr.Rows = append(append(numbered(h.read.asks), ""), r.Rows...)
				h.report = &nr
			}
		})
	}()
}
