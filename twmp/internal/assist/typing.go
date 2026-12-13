package assist

import (
	"strings"
	"unicode/utf8"

	"github.com/mrdon/twvault/internal/events"
)

// typed takes keys the player typed into the game (Input.Typed), ahead
// of the turn that echoes them: the stream holds an echo-only turn back
// for events.EchoTimeout, so without the keys the helper would offer
// errands onto a half-typed command for seconds, and give Auto-haggle
// back seconds after the answer was erased. keys "" (not known) counts
// as something typed; the next turn says what the line really holds.
func (h *helper) typed(keys string) {
	if keys == "" {
		h.typing += "?"
	}
	for _, r := range keys {
		switch r {
		case '\r', '\n':
			// Sent: the game answers in a turn; until then nothing runs.
			h.typing = "\r"
		case '\b', 0x7f:
			if h.typing != "\r" {
				_, n := utf8.DecodeLastRuneInString(h.typing)
				h.typing = h.typing[:len(h.typing)-n]
			}
		default:
			if r >= ' ' && h.typing != "\r" {
				h.typing += string(r)
			}
		}
	}
	if h.prompt != events.PromptPortHaggle {
		return
	}
	switch {
	case h.typing == "" && h.asking != nil:
		// Erased: the question is the player's again, at once.
		h.question, h.asking = h.asking, nil
	case h.typing != "" && h.question != nil:
		// An answer begun: Auto-haggle would type into it.
		h.asking, h.question = h.question, nil
	}
}

// midAnswer says whether the player has typed at the game's prompt
// and not sent it: anything sent now would land after it.
func (h *helper) midAnswer() bool {
	return h.typing != "" && (h.prompt == events.PromptCommand || h.prompt == events.PromptPortHaggle)
}

// sends says whether an item sends the game anything; reports,
// settings and writing scripts don't (Path may plot: it checks for
// itself). Those run wherever the player is, errand or not.
func sends(id string) bool {
	kind, rest, _ := strings.Cut(id, ":")
	switch kind {
	case "hazards", "ports", "deadends", "ssmpairs", "tradepairs", "stopat", "haggle", "forget", "note", "path",
		"scriptsrc", "ask", "change", "question":
		return false
	case "draft":
		return rest == "run"
	}
	return true
}
