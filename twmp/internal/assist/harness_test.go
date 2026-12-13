package assist_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/mrdon/twvault/twmp/internal/assist"
	"github.com/mrdon/twvault/twmp/internal/assist/textui"
)

// views collects what the helper shows.
type views struct {
	mu    sync.Mutex
	first *assist.View
	last  assist.View
	n     int           // views shown
	block chan struct{} // when set, show waits for it: a stuck front end
	ch    chan struct{}
}

func (v *views) show(view assist.View) {
	v.mu.Lock()
	b := v.block
	v.mu.Unlock()
	if b != nil {
		<-b
	}
	v.mu.Lock()
	if v.first == nil {
		v.first = &view
	}
	v.last = view
	v.n++
	v.mu.Unlock()
	select {
	case v.ch <- struct{}{}:
	default:
	}
}

// until waits for a view that ok accepts.
func (v *views) until(t *testing.T, what string, ok func(assist.View) bool) assist.View {
	t.Helper()
	return v.after(t, 0, what, ok)
}

func (v *views) count() int {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.n
}

// after waits for a view that ok accepts, shown after the n'th.
func (v *views) after(t *testing.T, n int, what string, ok func(assist.View) bool) assist.View {
	t.Helper()
	// A hang detector, not a speed check: a script run to its step or
	// memory limit took over 5 s while the game packages' tests ran
	// alongside.
	deadline := time.After(raceSlowdown * 20 * time.Second)
	for {
		v.mu.Lock()
		last, shown := v.last, v.n
		v.mu.Unlock()
		if shown > n && ok(last) {
			return last
		}
		select {
		case <-v.ch:
		case <-deadline:
			t.Fatalf("no view %s; last:\n%s", what, textui.Menu(last))
		}
	}
}

type memStore struct {
	mu sync.Mutex
	b  []byte
}

func (s *memStore) Load(context.Context) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b, nil
}

func (s *memStore) Save(_ context.Context, b []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.b = b
	return nil
}

func (s *memStore) saved() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return string(s.b)
}

// call is one call to the game with the helper running.
type call struct {
	g      *fakeGame
	v      *views
	in     chan assist.Input
	ended  chan error
	cancel context.CancelFunc
}

// open starts the helper on a fake game, before the game starts.
func open(t *testing.T, store assist.Store, setup ...func(*fakeGame)) *call {
	g, link := newFakeGame(t)
	for _, f := range setup {
		f(g)
	}
	c := &call{g: g, v: &views{ch: make(chan struct{}, 1)}, in: make(chan assist.Input, 4), ended: make(chan error, 1)}
	ctx, cancel := context.WithCancel(context.Background())
	c.cancel = cancel
	t.Cleanup(cancel)
	go func() { c.ended <- assist.Run(ctx, link, store, c.v.show, c.in) }()
	return c
}

// play starts a call and waits for the helper to be ready in sector 1.
func play(t *testing.T, store assist.Store, setup ...func(*fakeGame)) *call {
	c := open(t, store, setup...)
	c.g.start()
	c.ready(t)
	// The helper's I at the first prompt (errand_look.go) is the call's,
	// not the test's: its commands start after it.
	c.quiet()
	c.g.forget()
	return c
}

// gate makes each action from here on wait for the returned channel.
// Set after play, not in its setup, so the call's own I at the first
// prompt is not held at the gate.
func (c *call) gate() chan struct{} {
	gate := make(chan struct{})
	c.g.mu.Lock()
	c.g.gate = gate
	c.g.mu.Unlock()
	return gate
}

func (c *call) ready(t *testing.T) assist.View {
	t.Helper()
	return c.v.until(t, "ready", func(v assist.View) bool { return v.Ready && v.Running == nil })
}

// run picks an item by key, as a player would in the menu, and waits
// for the helper to be ready again with a note or a report.
func (c *call) run(t *testing.T, key string, answers ...string) assist.View {
	t.Helper()
	v := c.ready(t)
	it, ok := textui.Pick(v, key)
	if !ok {
		t.Fatalf("no item %s:\n%s", key, textui.Menu(v))
	}
	return c.runID(t, it.ID, answers...)
}

// runID runs an item by its ID.
func (c *call) runID(t *testing.T, id string, answers ...string) assist.View {
	t.Helper()
	n := c.quiet()
	c.in <- assist.Input{Run: id, Answers: answers}
	return c.settle(t, n)
}

// quiet waits for the game's events to be written and the helper to
// show the last of them, so a view after it answers the next input.
func (c *call) quiet() int {
	c.g.writing.Wait()
	for {
		n := c.v.count()
		time.Sleep(20 * time.Millisecond)
		if c.v.count() == n {
			return n
		}
	}
}

// settle waits for the input sent after the n'th view to end.
func (c *call) settle(t *testing.T, n int) assist.View {
	t.Helper()
	return c.v.after(t, n, "settled", func(v assist.View) bool {
		return v.Ready && v.Running == nil && (v.Note != "" || v.Report != nil)
	})
}

// hangUp ends the call: the stream ends, and the notebook is saved.
func (c *call) hangUp(t *testing.T) {
	t.Helper()
	c.g.pw.Close()
	if err := <-c.ended; err != nil {
		t.Fatal(err)
	}
}

func section(t *testing.T, v assist.View, id string) []string {
	t.Helper()
	s, _ := textui.Section(v, id)
	var out []string
	for _, it := range s.Items {
		out = append(out, it.Label)
	}
	return out
}
