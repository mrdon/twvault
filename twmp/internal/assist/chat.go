package assist

import (
	"context"
	"strings"
)

// A script's conversation is shown as a chat: the player's asks, the
// model's replies, each version of the script folded under its reply
// (the player opens one to read it). The report stays up while the
// model writes, so the player asks, waits and reads in one place.

// ChatLine is one message in Report.Chat.
type ChatLine struct {
	From string `json:"from"` // "you", "claude" or "run"
	Text string `json:"text,omitempty"`
	// Code is a script, shown folded.
	Code string `json:"code,omitempty"`
	// Pending: the model is still writing this one; Text, if any, says
	// what it is doing.
	Pending bool `json:"pending,omitempty"`
	// Failed: Text says why there is no script.
	Failed bool `json:"failed,omitempty"`
}

const (
	fromYou    = "you"
	fromClaude = "claude"
	fromRun    = "run" // how a run of the draft ended
)

// chatLines is a script's conversation as chat messages.
func chatLines(session []Exchange) []ChatLine {
	var out []ChatLine
	for _, ex := range session {
		if ex.Ask == "" {
			out = append(out, ChatLine{From: fromYou, Text: "My script as it stands:", Code: ex.Source})
			continue
		}
		reply := ex.Reply
		if reply == "" {
			reply = "Here it is."
		}
		for _, w := range ex.Warnings {
			reply += "\nWarning: " + w
		}
		out = append(out, ChatLine{From: fromYou, Text: ex.Ask}, ChatLine{From: fromClaude, Text: reply, Code: ex.Source})
	}
	return out
}

// chatReport shows lines as a chat, with a plain-text copy in Rows: the
// conversation, then the latest script in full.
func chatReport(title string, lines []ChatLine, items ...string) *Report {
	var rows []string
	code := ""
	for _, l := range lines {
		who := map[string]string{fromClaude: "Claude", fromRun: "Run"}[l.From]
		if who == "" {
			who = "You"
		}
		text := l.Text
		if l.Pending && text == "" {
			text = "Writing…"
		}
		for i, t := range strings.Split(text, "\n") {
			if i == 0 {
				t = who + ": " + t
			} else {
				t = "  " + t
			}
			rows = append(rows, t)
		}
		if l.Code != "" {
			code = l.Code
		}
	}
	if code != "" {
		rows = append(append(rows, ""), strings.Split(strings.TrimRight(code, "\n"), "\n")...)
	}
	return &Report{Title: title, Rows: rows, Code: true, Chat: lines, Items: items}
}

type progressKey struct{}

// WithProgress has a Writer (or Answerer) given ctx tell progress what
// it is doing, a few words for the player ("Looking at your pairs…"),
// shown while the chat waits.
func WithProgress(ctx context.Context, progress func(note string)) context.Context {
	return context.WithValue(ctx, progressKey{}, progress)
}

// Progress tells ctx's WithProgress, if any, note.
func Progress(ctx context.Context, note string) {
	if f, ok := ctx.Value(progressKey{}).(func(string)); ok {
		f(note)
	}
}
