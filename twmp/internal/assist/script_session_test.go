package assist_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/mrdon/twvault/twmp/internal/assist"
)

// versionWriter is the model, faked: each write is the next version of
// a one-warp script, and it keeps the history each was sent.
type versionWriter struct {
	mu   sync.Mutex
	sent [][]assist.Exchange
}

func (w *versionWriter) Write(_ context.Context, history []assist.Exchange, ask string, _ assist.TraderView) (assist.Exchange, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.sent = append(w.sent, slices.Clone(history))
	n := len(w.sent)
	src := fmt.Sprintf("meta = {\"name\": \"Hop\"}\ndef main(a):\n    move(%d)\n", n+1)
	return assist.Exchange{Ask: ask, Source: src, Warnings: []string{fmt.Sprintf("version %d", n)}}, nil
}

func asks(h []assist.Exchange) []string {
	var out []string
	for _, x := range h {
		out = append(out, x.Ask)
	}
	return out
}

// A draft is refined with follow-ups that carry the conversation, saved
// with it, and changed again later from the saved script, replacing its
// source.
func TestScriptConversation(t *testing.T) {
	store := scripts()
	w := &versionWriter{}
	c := playWith(t, assist.Options{Scripts: store, Writer: w})
	draft := func(input assist.Input) assist.View {
		t.Helper()
		n := c.quiet()
		c.in <- input
		return c.v.after(t, n, "draft", func(v assist.View) bool { return strings.HasPrefix(v.Note, "Draft ready") })
	}
	draft(assist.Input{Run: "ask", Answers: []string{"go to 2"}})
	v := draft(assist.Input{Run: "draft:change", Answers: []string{"go to 3 instead"}})
	chat := v.Report.Chat
	if len(chat) != 4 || chat[0].From != "you" || chat[0].Text != "go to 2" || chat[2].Text != "go to 3 instead" ||
		chat[3].From != "claude" || chat[3].Text != "Here it is.\nWarning: version 2" || !strings.Contains(chat[3].Code, "move(3)") {
		t.Fatalf("chat %+v", chat)
	}
	if !slices.Contains(v.Report.Rows, "    move(3)") || !slices.Contains(v.Report.Rows, "You: go to 3 instead") {
		t.Fatalf("rows %q", v.Report.Rows)
	}
	if got := asks(w.sent[1]); !slices.Equal(got, []string{"go to 2"}) {
		t.Fatalf("the follow-up was sent %q", got)
	}
	if v := c.runID(t, "draft:save"); v.Note != "Saved Hop." {
		t.Fatalf("save: %q", v.Note)
	}
	if len(store.list) != 1 || !slices.Equal(asks(store.sessions["s1"]), []string{"go to 2", "go to 3 instead"}) {
		t.Fatalf("saved %+v %+v", store.list, store.sessions)
	}

	// Later: change the saved script; the model gets its conversation.
	draft(assist.Input{Run: "change", Answers: []string{"Hop", "go to 4"}})
	if got := asks(w.sent[2]); !slices.Equal(got, []string{"go to 2", "go to 3 instead"}) {
		t.Fatalf("the change was sent %q", got)
	}
	if v := c.runID(t, "draft:save"); v.Note != "Saved Hop." {
		t.Fatalf("save: %q", v.Note)
	}
	if len(store.list) != 1 || !strings.Contains(store.list[0].Source, "move(4)") || len(store.sessions["s1"]) != 3 {
		t.Fatalf("replaced %+v %+v", store.list, store.sessions)
	}
	if _, ok := scriptItem(c.ready(t), "Hop"); !ok {
		t.Fatal("the script is not listed")
	}
}

// A conversation keeps its latest exchanges, and a script changed
// outside it (pasted) joins it before the next ask.
func TestSessionHelpers(t *testing.T) {
	var s []assist.Exchange
	for i := range assist.MaxSession + 3 {
		s = append(s, assist.Exchange{Ask: fmt.Sprint(i), Source: fmt.Sprint(i)})
	}
	s = assist.TrimSession(s)
	if len(s) != assist.MaxSession || s[0].Ask != "3" {
		t.Fatalf("%+v", s)
	}
	if got := assist.WithCurrent(s, "12"); len(got) != len(s) {
		t.Fatal("added the current source again")
	}
	if got := assist.WithCurrent(s, "pasted"); len(got) != len(s)+1 || got[len(got)-1].Ask != "" {
		t.Fatalf("%+v", got)
	}
}

// gatedWriter writes once let through, or fails with fail.
type gatedWriter struct {
	gate chan struct{}
	fail error
}

func (w gatedWriter) Write(context.Context, []assist.Exchange, string, assist.TraderView) (assist.Exchange, error) {
	<-w.gate
	if w.fail != nil {
		return assist.Exchange{}, w.fail
	}
	return assist.Exchange{Ask: "go to 2", Reply: "Moves to 2.", Source: "meta = {\"name\": \"Hop\"}\ndef main(a):\n    move(2)\n"}, nil
}

// The chat is up while the model writes (the ask, then Claude writing)
// and shows the model's reply with its script, or why there is none.
func TestChatWhileWriting(t *testing.T) {
	for _, fail := range []error{nil, errors.New("the model is busy")} {
		w := gatedWriter{gate: make(chan struct{}), fail: fail}
		c := playWith(t, assist.Options{Scripts: scripts(), Writer: w})
		n := c.quiet()
		c.in <- assist.Input{Run: "ask", Answers: []string{"go to 2"}}
		v := c.v.after(t, n, "writing", func(v assist.View) bool { return v.Report != nil })
		if ch := v.Report.Chat; len(ch) != 2 || ch[0].Text != "go to 2" || !ch[1].Pending || v.Report.Title != "New script" {
			t.Fatalf("while writing: %+v", v.Report)
		}
		n = c.quiet()
		close(w.gate)
		v = c.v.after(t, n, "written", func(v assist.View) bool { return v.Report != nil && !v.Report.Chat[1].Pending })
		ch := v.Report.Chat
		switch {
		case fail == nil && (ch[1].Text != "Moves to 2." || !strings.Contains(ch[1].Code, "move(2)") || ch[1].Failed):
			t.Fatalf("draft: %+v", ch)
		case fail != nil && (ch[1].Text != "No script: the model is busy" || !ch[1].Failed || len(v.Report.Items) != 0):
			t.Fatalf("failed: %+v", v.Report)
		}
	}
}

// queueWriter is the model, faked: each write waits for the gate, then
// is the next version, keeping what it was asked.
type queueWriter struct {
	gate chan struct{}
	mu   sync.Mutex
	asks []string
	hist [][]assist.Exchange
}

func (w *queueWriter) Write(_ context.Context, history []assist.Exchange, ask string, _ assist.TraderView) (assist.Exchange, error) {
	<-w.gate
	w.mu.Lock()
	defer w.mu.Unlock()
	w.asks = append(w.asks, ask)
	w.hist = append(w.hist, slices.Clone(history))
	src := fmt.Sprintf("meta = {\"name\": \"Hop\"}\ndef main(a):\n    move(%d)\n", len(w.asks)+1)
	return assist.Exchange{Ask: ask, Source: src}, nil
}

// A change said while the model still writes isn't refused: it is kept
// and asked of the new draft, all of them in one ask, before the draft
// is shown (Bridge, 2026-12-21: "Already writing one.").
func TestChangeWhileWriting(t *testing.T) {
	w := &queueWriter{gate: make(chan struct{}, 4)}
	c := playWith(t, assist.Options{Scripts: scripts(), Writer: w})
	n := c.quiet()
	c.in <- assist.Input{Run: "ask", Answers: []string{"find a dead end"}}
	c.v.after(t, n, "writing", func(v assist.View) bool { return strings.HasPrefix(v.Note, "Writing") })
	for _, ch := range []string{"skip unknown densities", "and avoid 83"} {
		n = c.quiet()
		c.in <- assist.Input{Run: "draft:change", Answers: []string{ch}}
		if v := c.v.after(t, n, "queued", func(v assist.View) bool { return strings.HasPrefix(v.Note, "Change noted") }); v.NoteKind == "failed" {
			t.Fatalf("change refused: %q", v.Note)
		}
	}
	n = c.quiet()
	w.gate <- struct{}{}
	w.gate <- struct{}{}
	v := c.v.after(t, n, "draft", func(v assist.View) bool { return strings.HasPrefix(v.Note, "Draft ready") })
	w.mu.Lock()
	defer w.mu.Unlock()
	if !slices.Equal(w.asks, []string{"find a dead end", "skip unknown densities\nand avoid 83"}) {
		t.Fatalf("asked %q", w.asks)
	}
	if got := asks(w.hist[1]); !slices.Equal(got, []string{"find a dead end"}) {
		t.Fatalf("the queued change was sent with %q", got)
	}
	if !slices.ContainsFunc(v.Report.Rows, func(r string) bool { return strings.Contains(r, "move(3)") }) {
		t.Fatalf("shown %q", v.Report.Rows)
	}
}
