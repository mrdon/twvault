package assist_test

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"testing"

	"github.com/mrdon/twvault/twmp/internal/assist"
)

// panicAnswerer panics on its first question, then answers.
type panicAnswerer struct {
	fakeAnswerer
	panicked bool
}

func (a *panicAnswerer) Answer(ctx context.Context, q string, view assist.TraderView) (assist.GameAnswer, error) {
	if !a.panicked {
		a.panicked = true
		panic("boom")
	}
	return a.fakeAnswerer.Answer(ctx, q, view)
}

// A panic in the helper ends that step, not the server: the player gets
// the failure note an error would give, and the helper answers the next
// question as usual.
func TestHelperSurvivesAPanic(t *testing.T) {
	a := &panicAnswerer{}
	var mu sync.Mutex
	var reported []string
	c := playWith(t, assist.Options{Scripts: scripts(), Answerer: a, OnPanic: func(where string, p any, stack []byte) {
		mu.Lock()
		defer mu.Unlock()
		reported = append(reported, fmt.Sprintf("%s: %v %t", where, p, len(stack) > 0))
	}})
	n := c.quiet()
	c.in <- assist.Input{Run: "question", Answers: []string{"how do I rob a port?"}}
	v := c.v.after(t, n, "failed", func(v assist.View) bool { return v.NoteKind == assist.NoteFailed })
	if v.Note != "No answer: something went wrong." {
		t.Fatalf("note %q", v.Note)
	}
	n = c.quiet()
	c.in <- assist.Input{Run: "question", Answers: []string{"how do I rob a port?"}}
	v = c.v.after(t, n, "answer", func(v assist.View) bool { return v.Report != nil })
	if v.Report.Title != "Q: how do I rob a port?" {
		t.Fatalf("report %+v", v.Report)
	}
	mu.Lock()
	defer mu.Unlock()
	if !slices.Equal(reported, []string{"question: boom true"}) {
		t.Fatalf("reported %q", reported)
	}
}
