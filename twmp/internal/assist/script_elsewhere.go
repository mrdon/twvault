package assist

import (
	"errors"
	"maps"
	"slices"
	"strings"

	"github.com/canonical/starlark/starlark"

	"github.com/mrdon/twvault/internal/events"
)

// Scripts away from their main prompt. A script is listed only where its
// "when" holds (script_menu.go's holds), so the menu stays short; meta's
// "runs_from" names other prompts it can start from too. There one item,
// More scripts…, picks among them, and the pick's own item (its asks)
// then opens: View.Open. The script adapts to where it started: prompt()
// says where, to_command() gets back to the command prompt. Nothing here
// travels or changes prompt to make a script runnable.

const moreScriptsID = "morescripts"

// picked is the script last picked from More scripts…: its item is
// listed while the game waits at the prompt (and sector) it was picked
// at, so its asks can be put and answered.
type picked struct {
	id     string
	prompt string
	sector int
}

// portable are the helper's own menu items whose bundled script has a
// runs_from: by item ID, the script's file and the item. Elsewhere they
// are offered through More scripts… as the player's are.
var portable = map[string]struct {
	file string
	item func(h *helper, pk *picks) (Item, bool)
}{
	"movecol": {moveColonistsScript, (*helper).moveColonistsItem},
}

// runsHere says whether a script can start here though it isn't its
// main prompt: the prompt is one of its runs_from, and its sector
// conditions (sectors, at_port, at_stardock) hold.
func (h *helper) runsHere(sc *Script) bool {
	if !h.start || h.wrecked || h.w.Here == 0 || h.prompt == sc.mainPrompt() || !slices.Contains(sc.RunsFrom, h.prompt) {
		return false
	}
	if len(sc.Sectors) > 0 && !slices.Contains(sc.Sectors, h.w.Here) {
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

// runnable: the script can start now, listed or through More scripts….
func (h *helper) runnable(sc *Script) bool { return h.holds(sc) || h.runsHere(sc) }

// elsewhere is what More scripts… offers here: the item IDs and names
// of the scripts that run here but aren't listed.
func (h *helper) elsewhere(pk *picks) (ids, names []string) {
	for _, sc := range h.scripts {
		if h.runsHere(sc) {
			ids, names = append(ids, "script:"+sc.ID), append(names, sc.Name)
		}
	}
	for _, id := range slices.Sorted(maps.Keys(portable)) {
		p := portable[id]
		if !h.runsHere(BundledScript(p.file)) {
			continue
		}
		if it, ok := p.item(h, pk); ok {
			ids, names = append(ids, id), append(names, it.Label)
		}
	}
	return ids, names
}

// awayReady: the game waits idle at a prompt other than the command
// prompt and some script can start there, so the helper is Ready.
func (h *helper) awayReady() bool {
	if !h.start || h.errand != nil || h.wrecked || h.prompt == events.PromptCommand || !slices.Contains(RunsFroms, h.prompt) {
		return false
	}
	if slices.ContainsFunc(h.scripts, h.runnable) || h.draft != nil && h.runnable(h.draft.sc) {
		return true
	}
	ids, _ := h.elsewhere(&picks{h: h})
	return len(ids) > 0
}

// moreItems are the Scripts section's items for scripts away from their
// main prompt: the one picked (while it can start here), then More
// scripts… to pick another. key hands out the section's keys.
func (h *helper) moreItems(pk *picks, key func() string, listed []Item) []Item {
	ids, names := h.elsewhere(pk)
	if len(ids) == 0 {
		return nil
	}
	var out []Item
	if p := h.picked; p != nil && p.prompt == h.prompt && p.sector == h.w.Here && slices.Contains(ids, p.id) &&
		!slices.ContainsFunc(listed, func(it Item) bool { return it.ID == p.id }) {
		if it, ok := h.elsewhereItem(p.id, pk); ok {
			it.Key = key()
			out = append(out, it)
		}
	}
	more := "Scripts that can start from this " + promptWords(h.prompt) + " too (their runs_from); each is listed where it mainly runs. Pick one, then answer its questions."
	return append(out, Item{ID: moreScriptsID, Key: key(), Label: "More scripts…", Detail: plural(len(ids), "script"), More: more,
		Submit: "Pick", Asks: []Ask{{Prompt: "Script", Default: ids[0], Choices: ids, Labels: names}}})
}

// elsewhereItem is the item of a script picked from More scripts….
func (h *helper) elsewhereItem(id string, pk *picks) (Item, bool) {
	if p, ok := portable[id]; ok {
		return p.item(h, pk)
	}
	i := slices.IndexFunc(h.scripts, func(s *Script) bool { return "script:"+s.ID == id })
	if i < 0 {
		return Item{}, false
	}
	sc := h.scripts[i]
	return h.scriptItem(id, sc.Name, sc, "", pk), true
}

// chooseMore takes More scripts…'s pick (an item ID or a name): its
// item is listed here, and the next View opens it.
func (h *helper) chooseMore(answers []string) error {
	ids, names := h.elsewhere(&picks{h: h})
	a := answer(answers, 0)
	if a == "" && len(ids) > 0 {
		a = ids[0]
	}
	i := slices.IndexFunc(ids, func(id string) bool { return id == a })
	if i < 0 {
		i = slices.IndexFunc(names, func(n string) bool { return strings.EqualFold(n, a) })
	}
	if i < 0 {
		return errors.New("No such script runs from here.")
	}
	h.picked = &picked{id: ids[i], prompt: h.prompt, sector: h.w.Here}
	h.open = ids[i]
	return nil
}

// portableReady says whether a portable item may start at this prompt:
// the command prompt, or one its script's runs_from names.
func (h *helper) portableReady(kind string) bool {
	p, ok := portable[kind]
	return ok && h.prompt != events.PromptCommand && h.runsHere(BundledScript(p.file))
}

// promptWords names a prompt for the player.
func promptWords(prompt string) string {
	switch prompt {
	case events.PromptCommand:
		return "command prompt"
	case events.PromptPlanet:
		return "planet's prompt"
	case events.PromptCitadel:
		return "citadel's prompt"
	case events.PromptStardock:
		return "StarDock's prompt"
	case events.PromptComputer:
		return "computer's prompt"
	case events.PromptCorp:
		return "corporation menu"
	}
	return prompt + " prompt"
}

// toCommand is to_command(): back to the command prompt from wherever
// the game waits (the game's escape action: lifts off a planet, leaves a
// citadel, the StarDock, the computer, answering nothing that spends
// turns, credits or cargo). At the command prompt already it sends
// nothing. At a fighter encounter or a ship's hail it ends not ok,
// reason "blocked": those ways out cost something, the script's choice.
var toCommand = act(func(h *helper, args starlark.Tuple, kw []starlark.Tuple) (*pending, error) {
	if err := starlark.UnpackArgs("to_command", args, kw); err != nil {
		return nil, err
	}
	if h.prompt == events.PromptCommand {
		return &pending{settled: moveResult(h.w.Here, "", "")}, nil
	}
	return do("escape", nil), nil
})

// wrongPrompt is why an action didn't start: the game waits elsewhere.
func wrongPrompt(action, prompt string) string {
	return action + " doesn't start at the " + promptWords(prompt) + ": check prompt(), and to_command() first"
}

// pickedID is the item picked from More scripts…, "" if none.
func (h *helper) pickedID() string {
	if h.picked == nil {
		return ""
	}
	return h.picked.id
}
