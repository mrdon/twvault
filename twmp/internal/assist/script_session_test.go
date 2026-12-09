package assist_test

import (
	"context"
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
	if r := v.Report.Rows; !slices.Equal(r[:4], []string{"1. go to 2", "2. go to 3 instead", "Warning: version 2", ""}) ||
		!slices.Contains(r, "    move(3)") {
		t.Fatalf("report %q", r)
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
