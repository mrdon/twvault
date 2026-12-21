package bridge

import (
	"encoding/json"
	"strings"

	"github.com/mrdon/twvault/twmp/internal/scriptai"
)

// hearTool is how the model answers: forced, so its reply is always
// this shape or nothing. Check still trusts none of it.
var hearTool = scriptai.ToolSpec{
	Name:        "heard",
	Description: "Say what the utterance was.",
	Properties: map[string]any{
		"kind": map[string]any{"type": "string",
			"enum": []string{KindQuick, KindPlan, KindChange, KindApprove, KindQuestion, KindKeys, KindIgnore}},
		"run": map[string]any{"type": "string",
			"description": "quick only: the id of the one item that does it."},
		"answers": map[string]any{"type": "array", "items": map[string]any{"type": "string"},
			"description": "quick only: one per ask of that item, in order; \"\" for its default."},
		"confirm": map[string]any{"type": "string",
			"description": "quick only, rarely: one short line saying how what would happen differs from what was said."},
		"keys": map[string]any{"type": "string",
			"description": "keys: what to type into the game, \"\\r\" for Enter. plan in mode prompt: the keys that back out of the game's prompt to its command prompt first."},
		"goal": map[string]any{"type": "string",
			"description": "plan: the order as a self-contained goal for the script writer, misheard words fixed, \"there\"/\"that\"/\"do it\" filled in from the plan or answer on screen. change: only what the player changed or added, never a restatement of the whole plan."},
		"say": map[string]any{"type": "string", "description": "optional: a few words to show the player."},
		"why": map[string]any{"type": "string", "description": "a short reason for the kind."},
	},
	Required: []string{"kind", "why"},
}

// Check is the model's reply, raw, made safe: it parses, its kind fits
// the mode, and a quick order names an item h offers with one valid
// answer per ask. Anything else is an Ignore saying why.
func Check(h Hearing, raw json.RawMessage) Heard {
	var r Heard
	if err := json.Unmarshal(raw, &r); err != nil {
		return Ignore("couldn't read the computer's answer")
	}
	why := cut(r.Why, maxLine)
	if why == "" {
		why = r.Kind
	}
	out := Heard{Kind: r.Kind, Say: cut(r.Say, maxLine), Why: why}
	if r.Kind == KindPlan || r.Kind == KindChange {
		out.Goal = cut(r.Goal, MaxGoal)
	}
	switch r.Kind {
	case KindIgnore:
		return Ignore(why)
	case KindQuestion:
		// The classifier only sorts; the answer comes from the
		// answerer (Answer), so nothing it says here is shown.
		out.Say = ""
		return out
	case KindKeys:
		return checkKeys(h, r, out)
	case KindPlan, KindChange, KindApprove, KindQuick:
	default:
		return Ignore("the computer's answer made no sense")
	}
	// During a run only stop (spotted in the browser) and questions
	// count: nothing is queued (docs/bridge.md).
	if h.Mode == ModeRunning {
		return Ignore("a run is under way; say stop first")
	}
	// At the game's own prompt no item is usable yet: an order comes
	// with the keys that back out of the prompt, and runs as a plan
	// once the helper is ready (docs/bridge.md, Hearing).
	if h.Mode == ModePrompt {
		return checkBackout(r, out)
	}
	switch r.Kind {
	case KindChange:
		if h.Mode != ModePlanning {
			out.Kind = KindPlan // a change to no plan is a new one
		}
		return out
	case KindApprove:
		// Idle too: a quick order may wait on its confirm; the layout
		// acts only if something waits.
		return out
	case KindPlan:
		return out
	}
	return checkQuick(h, r, out)
}

// checkQuick is a quick order checked against the items.
func checkQuick(h Hearing, r, out Heard) Heard {
	var item *Item
	for i := range h.Items {
		if h.Items[i].ID == r.Run {
			item = &h.Items[i]
			break
		}
	}
	if item == nil {
		return Ignore("no such order here")
	}
	if len(r.Answers) != len(item.Asks) {
		return Ignore("the order's answers didn't fit")
	}
	out.Run = item.ID
	for i, a := range item.Asks {
		ans, ok := answer(a, r.Answers[i])
		if !ok {
			return Ignore("an answer isn't one of the choices")
		}
		out.Answers = append(out.Answers, ans)
	}
	out.Confirm = cut(r.Confirm, maxLine)
	return out
}

// answer is s as the answer to a: "" (the default), one of its choices
// (or a choice's label, as that choice), or with no choices, or a
// Search ask, the text itself.
func answer(a Ask, s string) (string, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", true
	}
	for i, c := range a.Choices {
		if strings.EqualFold(s, c) || (i < len(a.Labels) && strings.EqualFold(s, a.Labels[i])) {
			return c, true
		}
	}
	if len(a.Choices) == 0 || a.Search {
		if len([]rune(s)) > maxLine {
			return "", false
		}
		return strings.Join(strings.Fields(s), " "), true
	}
	return "", false
}

// checkKeys is a keys answer: only at the game's own prompt, and only
// printable ASCII and Enter, so speech can't send control keys.
func checkKeys(h Hearing, r, out Heard) Heard {
	if h.Mode != ModePrompt {
		return Ignore("keys only answer the game's own prompts")
	}
	keys, bad := cleanKeys(r.Keys)
	if bad != "" {
		return Ignore(bad)
	}
	out.Keys = keys
	return out
}

// checkBackout is an order heard at the game's own prompt: a plan (a
// change or a quick order becomes one, as no item runs yet) with the
// keys that get the game back to its command prompt first.
func checkBackout(r, out Heard) Heard {
	if r.Kind == KindApprove {
		return Ignore("the game is asking something first")
	}
	out.Goal = cut(r.Goal, MaxGoal)
	if out.Goal == "" {
		return Ignore("the game is asking something first")
	}
	keys, bad := cleanKeys(r.Keys)
	if bad != "" {
		return Ignore("can't back out of the game's prompt: " + bad)
	}
	out.Kind, out.Keys = KindPlan, keys
	return out
}

// cleanKeys is keys made typeable, or why they can't be: only
// printable ASCII and Enter, so speech can't send control keys.
func cleanKeys(keys string) (string, string) {
	// A model may spell Enter out ("\\r" as two characters) or send a
	// newline; the game wants a carriage return either way.
	keys = strings.NewReplacer(`\r`, "\r", `\n`, "\r", "\r\n", "\r", "\n", "\r").Replace(keys)
	if keys == "" || len(keys) > MaxKeys {
		return "", "those keys don't fit a prompt"
	}
	for i := 0; i < len(keys); i++ {
		if c := keys[i]; c != '\r' && (c < 0x20 || c > 0x7e) {
			return "", "those keys can't be typed"
		}
	}
	return keys, ""
}
