package assist

import (
	"fmt"
	"maps"
	"runtime/debug"
	"sync/atomic"

	"github.com/mrdon/twvault/internal/log"
)

// A bug in the helper must never reach the server: a panic on any of
// its goroutines ends the process and every game on it. Each step of
// the event loop and each goroutine the helper starts recovers, logs
// the panic with its stack, reports it (Options.OnPanic: an automatic
// feedback entry) and carries on; the player sees at most the failure
// note an error there would give.

// panicLog logs and reports each distinct panic once per helper: a bug
// in view panics on every publish, several times a second, and one
// stack says it all. Goroutines share it: seen is copied on write and
// swapped in, never changed in place (a new panic is rare).
type panicLog struct {
	seen   atomic.Pointer[map[string]bool]
	report func(where string, p any, stack []byte)
}

// recovered handles a value recover returned (nil: no panic) and says
// whether there was one.
func (l *panicLog) recovered(where string, p any) bool {
	if p == nil {
		return false
	}
	if l == nil {
		l = &panicLog{} // logged, not reported
	}
	if l.first(where + ": " + fmt.Sprint(p)) {
		stack := debug.Stack()
		log.Error("assist: panic recovered", "in", where, "panic", p, "stack", string(stack))
		if l.report != nil {
			l.report(where, p, stack)
		}
	}
	return true
}

// first records key, saying whether it is new.
func (l *panicLog) first(key string) bool {
	for {
		old := l.seen.Load()
		if old != nil && (*old)[key] {
			return false
		}
		m := map[string]bool{key: true}
		if old != nil {
			maps.Copy(m, *old)
		}
		if l.seen.CompareAndSwap(old, &m) {
			return true
		}
	}
}

// guard runs one step of the event loop (an event, an input, a later),
// recovering a panic so the loop goes on with the next.
func (h *helper) guard(where string, f func()) {
	defer func() { h.panics.recovered(where, recover()) }()
	f()
}

// rescue, deferred first in a goroutine the helper starts, recovers a
// panic there; undo, if not nil, then runs on the event loop to clear
// what the goroutine would have (a busy flag) and say it failed.
func (h *helper) rescue(where string, undo func(*helper)) {
	if h.panics.recovered(where, recover()) && undo != nil {
		h.later(undo)
	}
}
