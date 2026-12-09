package assist

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/mrdon/twvault/internal/events"
)

// "Ask about the game": the player's question about playing 1.03d,
// answered by the model from the period guides on the player's own
// key. The model gets the question and nothing else: no game state
// (fog of war: it can't leak what the player hasn't seen, nor be
// steered by game text), so answers are general knowledge.

// Answerer answers a question about playing the game. It is given the
// player's words only.
type Answerer interface {
	Answer(ctx context.Context, question string) (GameAnswer, error)
}

// GameAnswer is a short answer and the guide sections it came from.
type GameAnswer struct {
	Lines   []string
	Sources []SourceLink
}

// SourceLink is a labelled link, for a front end to open in a new tab.
type SourceLink struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}

const (
	questionKey     = "Q"
	maxQuestion     = 500
	questionTimeout = 2 * time.Minute
)

// questionItem is the Scripts section's "Ask about the game", while a
// key is set.
func (h *helper) questionItem() []Item {
	if h.opts.Answerer == nil || h.prompt != events.PromptCommand {
		return nil
	}
	return []Item{{ID: "question", Key: questionKey, Label: "Ask about the game", Detail: "Claude",
		More: "A question about playing 1.03d; Claude answers briefly from the period guides, with links. It sees only your question.",
		Asks: []Ask{{Prompt: "Question", More: "In your words."}}}}
}

// askGame asks the model, off the helper's goroutine; the answer
// comes back through later as a report.
func (h *helper) askGame(q string) error {
	q = strings.TrimSpace(q)
	switch {
	case h.opts.Answerer == nil:
		return errors.New("Set your Claude API key on your account page first.")
	case h.inquiring:
		return errors.New("Already asking.")
	case q == "":
		return errors.New("What do you want to know?")
	case len(q) > maxQuestion:
		return fmt.Errorf("Keep it under %d characters.", maxQuestion)
	}
	h.inquiring = true
	h.setNote(done("Asking…"))
	a, ctx := h.opts.Answerer, h.ctx
	go func() {
		ctx, cancel := context.WithTimeout(ctx, questionTimeout)
		defer cancel()
		ans, err := a.Answer(ctx, q)
		h.later(func(h *helper) {
			h.inquiring = false
			if err != nil {
				h.setNote(fail("No answer: " + err.Error()))
				return
			}
			h.report = &Report{Title: "Q: " + q, Rows: ans.Lines, Links: ans.Sources}
			h.setNote(done("Answered."))
		})
	}()
	return nil
}
