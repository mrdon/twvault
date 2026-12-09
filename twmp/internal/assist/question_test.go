package assist_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"

	"github.com/mrdon/twvault/twmp/internal/assist"
	"github.com/mrdon/twvault/twmp/internal/assist/textui"
)

// fakeAnswerer is the model, faked: it keeps every question it is
// given, the only thing the helper hands it.
type fakeAnswerer struct {
	mu   sync.Mutex
	got  []string
	fail bool
	view assist.TraderView // the helper's, for the player's own data
}

func (a *fakeAnswerer) Answer(_ context.Context, q string, view assist.TraderView) (assist.GameAnswer, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.got = append(a.got, q)
	a.view = view
	if a.fail {
		return assist.GameAnswer{}, errors.New("Ask about the game only answers questions about playing 1.03d")
	}
	return assist.GameAnswer{Lines: []string{"Rob at -100 alignment or lower."},
		Sources: []assist.SourceLink{{Label: "TWTIPS 1.2, STEALROB", URL: "https://example.test/g.html#s-STEALROB-1"}}}, nil
}

// "Ask about the game" shows only with an answerer (the player's key);
// the answer is a report with its sources, the model given only the
// question; nothing is sent to the game.
func TestAskAboutTheGame(t *testing.T) {
	c := playWith(t, assist.Options{Scripts: scripts()})
	if _, ok := textui.Pick(c.ready(t), "Q"); ok {
		t.Fatal("Ask about the game offered without a key")
	}
	a := &fakeAnswerer{}
	c = playWith(t, assist.Options{Scripts: scripts(), Answerer: a})
	item, ok := textui.Pick(c.ready(t), "Q")
	if !ok || item.ID != "question" {
		t.Fatalf("no question item:\n%s", textui.Menu(c.ready(t)))
	}
	n := c.quiet()
	c.in <- assist.Input{Run: "question", Answers: []string{"  how do I rob a port? "}}
	v := c.v.after(t, n, "answer", func(v assist.View) bool { return v.Report != nil })
	if v.Report.Title != "Q: how do I rob a port?" || !slices.Equal(v.Report.Rows, []string{"Rob at -100 alignment or lower."}) ||
		len(v.Report.Links) != 1 || v.Report.Links[0].Label != "TWTIPS 1.2, STEALROB" {
		t.Fatalf("report %+v", v.Report)
	}
	if !slices.Equal(a.got, []string{"how do I rob a port?"}) {
		t.Fatalf("the model was given %q", a.got)
	}
	if len(c.g.commands()) != 0 {
		t.Fatal("asking sent the game something")
	}

	// A refusal is a failed note, not a report.
	a.fail = true
	n = c.quiet()
	c.in <- assist.Input{Run: "question", Answers: []string{"write my essay"}}
	v = c.v.after(t, n, "refusal", func(v assist.View) bool { return v.NoteKind == assist.NoteFailed })
	if v.Report != nil || v.Note != "No answer: Ask about the game only answers questions about playing 1.03d" {
		t.Fatalf("refusal: %q %+v", v.Note, v.Report)
	}
}
