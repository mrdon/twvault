//go:build js

package dos

import "time"

// In WebAssembly, Go shares one thread with the JavaScript event loop and
// only returns to it when every goroutine is blocked. A program that
// computes without waiting for input (a universe generator, say) would
// otherwise hold the thread until it exits, so messages from the page,
// such as a hang-up asking to Stop it, would wait until then. Every
// yieldInterval the machine sleeps briefly to let them through.
const yieldInterval = 100 * time.Millisecond

func (m *Machine) yieldTick() {
	if time.Since(m.yieldedAt) < yieldInterval {
		return
	}
	time.Sleep(time.Millisecond)
	m.yieldedAt = time.Now()
}
