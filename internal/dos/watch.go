package dos

import (
	"strings"
	"time"
)

// screenWatch fires fn once text appears on the local screen.
type screenWatch struct {
	text string
	fn   func()
}

type watchState struct {
	pending []screenWatch
	last    time.Time
}

const watchInterval = 100 * time.Millisecond

// OnScreen registers fn to run (on the machine's goroutine) the first time
// text appears on the local screen. Watches fire in registration order:
// each is only checked once the previous one has fired. Call before Run.
func (m *Machine) OnScreen(text string, fn func()) {
	m.watch.pending = append(m.watch.pending, screenWatch{text, fn})
}

// checkWatches is called from the run loop; it scans the screen at most
// every watchInterval.
func (m *Machine) checkWatches() {
	w := &m.watch
	if len(w.pending) == 0 {
		return
	}
	now := time.Now()
	if now.Sub(w.last) < watchInterval {
		return
	}
	w.last = now
	if strings.Contains(strings.Join(m.Screen(), "\n"), w.pending[0].text) {
		fn := w.pending[0].fn
		w.pending = w.pending[1:]
		fn()
	}
}
