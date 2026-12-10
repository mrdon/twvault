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
// key. In a game the model may also read the player's own trader data
// through a TraderView (fog of war: only what the player was shown, and
// no game text, which another player could have written to steer it).

// Answerer answers a question about playing the game: the player's
// words, and view (nil with no game attached) for their own data.
type Answerer interface {
	Answer(ctx context.Context, question string, view TraderView) (GameAnswer, error)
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
	return []Item{{ID: "question", Key: questionKey, Label: "Ask", Detail: "Claude",
		More: "Ask Claude about playing; it answers from the period guides.", Submit: "Ask",
		Asks: []Ask{{Prompt: "Question", Long: true}}}}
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
		defer h.rescue("question", func(h *helper) {
			h.inquiring = false
			h.setNote(fail("No answer: something went wrong."))
		})
		ctx, cancel := context.WithTimeout(ctx, questionTimeout)
		defer cancel()
		ans, err := a.Answer(ctx, q, traderView{h: h})
		h.later(func(h *helper) {
			h.inquiring = false
			if err != nil {
				h.setNote(fail("No answer: " + err.Error()))
				return
			}
			h.report = &Report{Title: "Q: " + q, Rows: ans.Lines, Links: ans.Sources, Markdown: true}
			h.setNote(done("Answered."))
		})
	}()
	return nil
}
