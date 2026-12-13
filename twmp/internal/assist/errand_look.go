package assist

import "github.com/mrdon/twvault/internal/events"

// lookIn types I at the call's first command prompt, as a player
// sitting down at the game would: its info display brings the ship's
// state (gear included) up to date before anything is offered, and
// costs no turns. Once a call, before the player has typed anything;
// it ends quietly, leaving no note and no Again.
type lookIn struct{ running }

func (*lookIn) label() string    { return "Looking over the ship" }
func (*lookIn) progress() string { return "" }

func (*lookIn) next(_ *helper, d *events.Done) (step, end) {
	if d == nil {
		return step{"info", map[string]any{}}, end{}
	}
	return step{}, end{}
}

// lookOnEntry starts lookIn at the call's first command prompt.
func (h *helper) lookOnEntry() {
	if h.looked || !h.ready() || h.prompt != events.PromptCommand || h.typing != "" || h.wrecked {
		return
	}
	h.looked = true
	h.launch(&lookIn{})
}
