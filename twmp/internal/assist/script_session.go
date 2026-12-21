package assist

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mrdon/twvault/internal/log"
)

// A script the model writes keeps its conversation: the player's asks
// and each version of the script, never game text. A follow-up ask
// ("stop when 20 turns are left") is sent with it, so the model changes
// the current script instead of starting over, and the conversation is
// kept with the saved script so the player can come back and ask for
// fixes later (docs/helper-scripts.md).

// Exchange is one turn of a script's conversation: what the player
// asked and the script that came of it. Ask "" is the script as it
// stood (saved, or pasted) when the player next asked for a change.
type Exchange struct {
	Ask string `json:"ask,omitempty"`
	// Reply is what the model said with the script: a sentence or two.
	Reply    string    `json:"reply,omitempty"`
	Source   string    `json:"source"`
	Warnings []string  `json:"warnings,omitempty"`
	At       time.Time `json:"at"`
}

// MaxSession is how many exchanges a script keeps: the latest.
const MaxSession = 10

// TrimSession keeps a session's latest MaxSession exchanges.
func TrimSession(s []Exchange) []Exchange {
	if len(s) > MaxSession {
		s = s[len(s)-MaxSession:]
	}
	return s
}

// WithCurrent is history ending in the script's current source: when
// the script was changed outside the conversation (pasted, or saved
// from an earlier version), its source is added, so the model changes
// what the player has and the history keeps the previous source.
func WithCurrent(history []Exchange, source string) []Exchange {
	if n := len(history); n > 0 && history[n-1].Source == source {
		return history
	}
	return append(history, Exchange{Source: source, At: time.Now()})
}

// draft is the script the model last wrote, until it is saved or
// discarded: its conversation, and the saved script it changes ("" for
// a new one).
type draft struct {
	sc      *Script
	session []Exchange
	of      string
}

func (d *draft) warnings() []string {
	if d == nil || len(d.session) == 0 {
		return nil
	}
	return d.session[len(d.session)-1].Warnings
}

// ask has the model write a new script, off the helper's goroutine.
func (h *helper) ask(goal string) error {
	return h.write(goal, "", nil)
}

// change has the model change the draft, or a saved script (id).
func (h *helper) change(id, ask string) error {
	if id == "" && h.drafting && strings.TrimSpace(ask) != "" {
		// A change said while the model still writes (the player adds
		// to an order mid-sentence): kept, and asked of the script it
		// writes as soon as it is done, all such changes in one ask.
		h.queued = append(h.queued, strings.TrimSpace(ask))
		h.setNote(done("Change noted: it goes in once this draft is written."))
		return nil
	}
	if id == "" {
		if h.draft == nil {
			return errors.New("No draft.")
		}
		return h.write(ask, h.draft.of, h.draft.session)
	}
	for _, sc := range h.scripts {
		if sc.ID == id {
			return h.write(ask, id, nil, sc.Source)
		}
	}
	return errors.New("No such script.")
}

// write runs the model on ask; the draft comes back through later. of
// is the saved script it changes, whose session (and current source)
// is read first.
func (h *helper) write(ask, of string, history []Exchange, current ...string) error {
	ask = strings.TrimSpace(ask)
	switch {
	case h.opts.Writer == nil:
		return errors.New("Set your Claude API key on your account page first.")
	case h.drafting:
		return errors.New("Already writing one.")
	case ask == "":
		return errors.New("What should the script do?")
	case len(ask) > maxGoal:
		return fmt.Errorf("Keep it under %d characters.", maxGoal)
	}
	h.drafting = true
	h.setNote(done("Writing a script…"))
	// The chat stays up while the model writes: what came before (the
	// draft's conversation, or the saved script), the ask, then Claude
	// writing.
	title := "New script"
	switch {
	case h.draft != nil && of == h.draft.of && history != nil:
		title = "Draft: " + h.draft.sc.Name
	case len(current) > 0:
		title = "Change script"
		history = WithCurrent(nil, current[0])
	}
	asked := append(chatLines(history), ChatLine{From: fromYou, Text: ask})
	writing := func(note string) *Report {
		return chatReport(title, append(slices.Clip(asked), ChatLine{From: fromClaude, Pending: true, Text: note}))
	}
	h.report = writing("")
	shown := h.report
	failed := func(h *helper, why string) {
		h.drafting = false
		if len(h.queued) > 0 {
			h.queued = nil
			why += " Your later change wasn't applied; say it again."
		}
		h.setNote(fail("No script: " + why))
		var items []string
		if h.draft != nil {
			items = draftItems
		}
		h.report = chatReport(title, append(slices.Clip(asked), ChatLine{From: fromClaude, Text: "No script: " + why, Failed: true}), items...)
	}
	w, st, ctx := h.opts.Writer, h.opts.Scripts, h.ctx
	// What the model is doing goes in its pending message, while that
	// chat is still the one shown.
	ctx = WithProgress(ctx, func(note string) {
		h.later(func(h *helper) {
			if h.report == shown {
				h.report = writing(note)
				shown = h.report
			}
		})
	})
	go func() {
		defer h.rescue("write script", func(h *helper) { failed(h, "something went wrong.") })
		ctx, cancel := context.WithTimeout(ctx, writeTimeout)
		defer cancel()
		var err error
		if len(current) > 0 && st != nil {
			if history, err = st.Session(ctx, of); err == nil {
				history = WithCurrent(history, current[0])
			}
		}
		var ex Exchange
		var sc *Script
		if err == nil {
			var sources []string
			for _, ex := range history {
				sources = append(sources, ex.Source)
			}
			ex, err = w.Write(ctx, history, ask, traderView{h: h, sources: sources})
		}
		if err == nil {
			sc, err = ParseScript(ex.Source)
		}
		h.later(func(h *helper) {
			if err != nil {
				failed(h, err.Error())
				return
			}
			h.drafting = false
			h.draft = &draft{sc: sc, session: TrimSession(append(history, ex)), of: of}
			if h.applyQueued() {
				return
			}
			// Shown at once: never run unseen.
			h.report = h.draftReport(h.draft)
			h.setNote(done("Draft ready."))
		})
	}()
	return nil
}

// applyQueued asks for the changes queued while the draft was being
// written, as one change to it: the draft in between is never shown,
// so it can't be run before the player's change is in. False when
// none were queued, or the change couldn't start (the draft is shown).
func (h *helper) applyQueued() bool {
	if len(h.queued) == 0 || h.draft == nil {
		return false
	}
	q := h.queued
	h.queued = nil
	for len(q) > 1 && len(strings.Join(q, "\n")) > maxGoal {
		q = q[1:] // the latest words matter most
	}
	ask := strings.Join(q, "\n")
	if r := []rune(ask); len(ask) > maxGoal {
		ask = string(r[:maxGoal/4])
	}
	return h.write(ask, h.draft.of, h.draft.session) == nil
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
		defer h.rescue("save script", func(h *helper) {
			h.saving = false
			h.setNote(fail("Couldn't save it. Try again."))
		})
		ctx, cancel := context.WithTimeout(ctx, saveTimeout)
		defer cancel()
		id, err := st.Save(ctx, d.sc, d.of, d.session)
		h.later(func(h *helper) {
			h.saving = false
			if err != nil {
				log.Error("assist: save script", "err", err)
				h.setNote(fail("Couldn't save it. Try again."))
				return
			}
			saved := *d.sc
			saved.ID = id
			replaced := false
			for i, sc := range h.scripts {
				if sc.ID == id {
					h.scripts[i], replaced = &saved, true
				}
			}
			if !replaced {
				h.scripts = append(h.scripts, &saved)
				h.starNew("script:" + id)
			}
			if h.draft == d {
				h.draft = nil
			}
			h.setNote(done("Saved " + saved.Name + "."))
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

// draftItems act on a draft, for buttons in its chat.
var draftItems = []string{"draft:run", "draft:save", "draft:change", "draft:discard"}

// draftReport shows a draft as the chat that wrote it: each ask, the
// model's reply with its script folded, and what Lint still finds.
// draftReport is the draft's chat, then how each run of it ended.
func (h *helper) draftReport(d *draft) *Report {
	return chatReport("Draft: "+d.sc.Name, append(chatLines(d.session), h.ranLines(d)...), draftItems...)
}

// sessionAsks are what the player asked in a script's conversation.
func sessionAsks(session []Exchange) []string {
	var out []string
	for _, ex := range session {
		ask := ex.Ask
		if ask == "" {
			ask = "(your script as it stood)"
		}
		out = append(out, ask)
	}
	return out
}

// numbered puts "1. " before each line.
func numbered(lines []string) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = fmt.Sprintf("%d. %s", i+1, l)
	}
	return out
}
