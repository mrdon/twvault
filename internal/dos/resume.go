package dos

import "time"

// Suspending and resuming a recorded run (docs/replay.md, "Resuming a
// run"): a server that has to restart stops a recorded game where it
// stands, with nothing the program can notice (no hang-up), and the next
// server replays the recording to that point and carries on live. The
// recording is the only state that crosses over, so the stop needs no
// machine snapshot.

// Suspend asks a running program to stop at the next batch boundary at
// which it is waiting for input (at a prompt), so nothing is cut off part
// way; Run then returns ErrStopped and a recording ends there. A replay
// catching up is not suspended until it has gone live. A program that
// never waits must be stopped with Stop. Safe to call from any
// goroutine.
func (m *Machine) Suspend() { m.suspendReq.Store(true) }

// suspendDue reports whether a Suspend can take effect now.
func (m *Machine) suspendDue() bool {
	return m.suspendReq.Load() && m.idle.waiting && !m.Replaying()
}

// GoLiveRecording ends a replay like GoLive, but keeps the run recorded:
// w takes the journal from here on, so it must already hold the replayed
// events (see replay.Tee), and the result replays as one run. clock is
// what the program's clock should read now: a resumed session's live
// time, which may be well past the replayed time (the restart took a
// while). The program sees the jump at its next timer tick, which the
// journal notes, as a PC whose clock was set forward; a clock behind the
// replayed time is ignored, since a DOS clock going backwards breaks
// programs that time things. Call it from ReplayDone.
func (m *Machine) GoLiveRecording(w JournalWriter, clock time.Time) {
	if !m.Replaying() {
		return
	}
	j := m.jr
	// The same journal stays the input gate, so pullAt carries on: a
	// look at the queue at the count where the replay stopped admits
	// nothing twice.
	j.r, j.w, j.have, j.eof, j.endReq = nil, w, false, false, false
	m.idle.replay = false
	in := m.Console.In
	in.mu.Lock()
	in.held = nil // typed while catching up: not for the game
	in.mu.Unlock()
	clock = maxTime(clock, m.clock)
	m.clockOff = clock.Sub(time.Now())
	m.lastTick = time.Now()
}

func maxTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return b
	}
	return a
}
