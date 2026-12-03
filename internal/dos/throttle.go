package dos

import (
	"sync/atomic"
	"time"
)

// A server runs many games on cores it shares with other apps, so a game
// that computes without pause (a bug, or a player who found a way to make
// it spin) must not take a whole core. The throttle measures the time the
// machine spends running instructions, not counting the host sleeps of a
// program waiting for input, and sleeps at batch boundaries to hold that
// to MaxBusy of the wall time.
//
// It counts time, not instructions, because one instruction can be a
// REP string operation of 64K iterations. Sleeping at a batch boundary is
// invisible to the program (docs/replay.md): it sees time only through
// the clock at timer ticks, so a throttled program sees a slower PC, and
// a replay, whose clock comes from its journal, runs the same.

// throttleBurst is how much unused share an idle machine can bank, so a
// game that waited for a key answers it at full speed.
const throttleBurst = 200 * time.Millisecond

// throttleSlice is the overdraft let run before sleeping it off, so the
// machine sleeps a few times a second, not after every batch.
const throttleSlice = 5 * time.Millisecond

type throttleState struct {
	at     time.Time     // end of the last accounting
	asleep time.Duration // idle.asleep at the last accounting
	credit time.Duration // busy time the machine may still use
	busy   atomic.Int64  // total busy time (ns), for CPUTime
}

// CPUTime is the wall time the machine has spent running the program,
// leaving out time it slept waiting for input or held back by MaxBusy.
// Safe to call from any goroutine, e.g. a watchdog sampling it to find a
// game that spins.
func (m *Machine) CPUTime() time.Duration { return time.Duration(m.thr.busy.Load()) }

// throttle accounts for the batch just run and, with MaxBusy set, sleeps
// off any busy time beyond the machine's share.
func (m *Machine) throttle() {
	t := &m.thr
	now := time.Now()
	if t.at.IsZero() {
		t.at, t.asleep = now, m.idle.asleep
		return
	}
	elapsed := now.Sub(t.at)
	busy := max(elapsed-(m.idle.asleep-t.asleep), 0)
	t.busy.Add(int64(busy))
	t.at, t.asleep = now, m.idle.asleep
	if m.MaxBusy <= 0 || m.MaxBusy >= 1 {
		return
	}
	t.credit += time.Duration(float64(elapsed)*m.MaxBusy) - busy
	t.credit = min(t.credit, throttleBurst)
	if t.credit > -throttleSlice {
		return
	}
	// Sleep until the share has caught up with the overdraft.
	d := time.Duration(float64(-t.credit) / m.MaxBusy)
	time.Sleep(d)
	after := time.Now()
	slept := after.Sub(now)
	t.credit += time.Duration(float64(slept) * m.MaxBusy)
	t.at = after
}
