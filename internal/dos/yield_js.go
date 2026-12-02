//go:build js

package dos

import (
	"runtime"
	"sync/atomic"
	"time"
)

// In WebAssembly, Go shares one thread with the JavaScript event loop and
// only returns to it when every goroutine is blocked. A program that
// computes without waiting for input (a universe generator, say) would
// otherwise hold the thread until it exits, so messages from the page,
// such as a hang-up asking to Stop it, would wait until then. Every
// yieldInterval the machine sleeps briefly to let them through.
//
// File I/O waits for the event loop too (the file system is JavaScript),
// so with two machines running, a player's helper and the game it talks
// to, a busy one (a terminal program polling its serial port) would hold
// up every file read of the other until its next sleep. Then the sleeps
// come every busyYieldInterval, falling on the same wall-clock boundaries
// for every machine so they park together and the loop gets its turn at
// once; in between, every goschedInterval a machine lets the other run.
const (
	yieldInterval     = 100 * time.Millisecond
	busyYieldInterval = 5 * time.Millisecond
	goschedInterval   = time.Millisecond
)

// running counts the machines in Run.
var running atomic.Int32

func machineStarted() { running.Add(1) }
func machineDone()    { running.Add(-1) }

func (m *Machine) yieldTick() {
	now := time.Now()
	every := yieldInterval
	if running.Load() > 1 {
		every = busyYieldInterval
	}
	if epoch := now.Truncate(every); epoch.After(m.yieldedAt) {
		m.yieldedAt = epoch
		time.Sleep(time.Millisecond)
		m.goschedAt = time.Now()
		return
	}
	if running.Load() > 1 && now.Sub(m.goschedAt) >= goschedInterval {
		runtime.Gosched()
		m.goschedAt = time.Now()
	}
}
