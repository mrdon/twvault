package assist

import (
	"sync/atomic"
	"time"
)

// publisher shows Views on its own goroutine, latest first: a front end
// slow to take one (a page whose socket is backed up) must never hold
// up the helper's play, and a View superseded before it was shown is
// skipped.
type publisher struct {
	show func(View)
	// panics: a page's show that panics loses that View, not the server.
	panics *panicLog
	// next is the View not yet shown: put swaps a new one in, flush
	// swaps it out; a View is never changed once put.
	next atomic.Pointer[View]
	wake chan struct{}
	quit chan struct{}
	done chan struct{}
}

func newPublisher(show func(View), panics *panicLog) *publisher {
	p := &publisher{show: show, panics: panics, wake: make(chan struct{}, 1), quit: make(chan struct{}), done: make(chan struct{})}
	go p.loop()
	return p
}

// put queues v, replacing any View not yet shown.
func (p *publisher) put(v View) {
	p.next.Store(&v)
	select {
	case p.wake <- struct{}{}:
	default:
	}
}

func (p *publisher) loop() {
	defer close(p.done)
	for {
		select {
		case <-p.wake:
			p.flush()
		case <-p.quit:
			p.flush() // the last View is always shown
			return
		}
	}
}

func (p *publisher) flush() {
	if v := p.next.Swap(nil); v != nil && p.show != nil {
		defer func() { p.panics.recovered("show", recover()) }()
		p.show(*v)
	}
}

// close shows the last View and stops, waiting a while for a show
// under way: a front end that never takes it must not keep Run.
func (p *publisher) close() {
	close(p.quit)
	select {
	case <-p.done:
	case <-time.After(5 * time.Second):
	}
}
