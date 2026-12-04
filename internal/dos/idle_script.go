package dos

import (
	"errors"
	"time"
)

// ErrInputTimeout is returned by Run when an unattended program waited
// for a keystroke longer than its InputTimeout.
var ErrInputTimeout = errors.New("program waited for input that never came")

// SetBatch turns off idle throttling for unattended runs (sysop utilities
// with no user attached). Some programs, like TW2002 v3's BIGBANG, poll the
// keyboard and call INT 28h between every step of long computations, which
// would otherwise look like an idle loop and be slowed by idle sleeps.
func (m *Machine) SetBatch(on bool) { m.idle.batch = on }

// TypeWhenIdle queues keystrokes to be typed one at a time, each once the
// program is waiting for input (blocked in a keyboard read, or polling with
// no other activity for a while). Used to answer setup utilities that
// flush the keyboard before their prompts.
func (m *Machine) TypeWhenIdle(keys string) {
	m.idle.script = append(m.idle.script, keys...)
}

// blocked is called when the program waits in a blocking keyboard read:
// a pending scripted key is typed at once.
func (t *idleTracker) blocked(in *Input) bool {
	t.waiting = true
	if t.onWait != nil {
		t.onWait()
		if in != nil {
			if _, ok := in.peek(); ok {
				return true // the event log typed a queued command
			}
		}
	}
	return in != nil && t.typeScripted(in)
}

// scriptQuiet is how long a program must have only polled the keyboard
// (no other service calls) before the next scripted key is typed. Some
// programs poll between steps of their work, so a few idle-looking polls
// alone don't prove a prompt is waiting.
const scriptQuiet = 500 * time.Millisecond

// typeScripted types the next scripted key, one per idle wait, so that
// keyboard flushes before a prompt cannot swallow the answers.
func (t *idleTracker) typeScripted(in *Input) bool {
	if len(t.script) == 0 {
		return false
	}
	now := time.Now()
	if t.quietSince.IsZero() {
		t.quietSince = now
	}
	if now.Sub(t.quietSince) < scriptQuiet {
		return false
	}
	in.Write(t.script[:1])
	t.script = t.script[1:]
	t.emptyPolls = 0
	t.quietSince = now
	return true
}

// waitedTooLong is called while the program waits in a blocking keyboard
// read with nothing to read. With InputTimeout set (an unattended run
// whose scripted answers have run out), it ends the program once the wait
// passes the timeout, instead of leaving it waiting forever.
func (m *Machine) waitedTooLong() bool {
	if m.InputTimeout <= 0 || len(m.idle.script) > 0 || m.idle.replay {
		return false
	}
	t := &m.idle
	if t.blockedSince.IsZero() {
		t.blockedSince = time.Now()
		return false
	}
	if time.Since(t.blockedSince) < m.InputTimeout {
		return false
	}
	m.inputTimedOut = true
	m.exit(0xFF)
	return true
}
