package dos

import (
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/mrdon/twvault/internal/cpu"
	"github.com/mrdon/twvault/internal/log"
)

// A session journal makes a run reproducible (docs/replay.md). The CPU is
// deterministic; what is not is everything the program learns from
// outside: the clock, the timer interrupt, keystrokes and file times. A
// recording machine notes each of those at the instruction count
// (cpu.Cycles) where the program observed it, and a replaying machine
// gives the program the same values at the same counts, with no keyboard
// and no sleeping, so it runs exactly as it did.

// Journal event kinds.
const (
	// JTick: a timer tick at a batch boundary. Time is the clock read
	// (Unix nanoseconds); Val is CS:IP at that point, which a replay
	// checks to catch divergence early.
	JTick byte = 1
	// JKeys: Keys (input queue entries, see Input) and, if Closed, the
	// hang-up became visible to the program.
	JKeys byte = 2
	// JPIT: Val is the timer counter value read.
	JPIT byte = 3
	// JFileTime: Val is a file's DOS date<<16 | time, from the host.
	JFileTime byte = 4
	// JEnd: the run ended here; Val is 0 when the program exited.
	JEnd byte = 5
)

// JournalEvent is one observation, at instruction count At.
type JournalEvent struct {
	Kind   byte
	At     uint64
	Time   int64
	Val    uint32
	Keys   []uint32
	Closed bool
}

// JournalWriter stores a recording's events in order.
type JournalWriter interface{ Put(JournalEvent) error }

// JournalReader gives them back; io.EOF ends the journal.
type JournalReader interface {
	Next() (JournalEvent, error)
}

// ErrReplayEnd is returned by Run when a replay reaches the end of its
// journal (or EndReplay) without the program exiting, and does not go
// live.
var ErrReplayEnd = errors.New("end of the replayed journal")

// DivergedError is returned by Run when a replayed program stops matching
// its journal: it observed something at a different instruction than
// when recorded, so the replay can no longer be trusted.
type DivergedError struct {
	At  uint64
	Msg string
}

func (e *DivergedError) Error() string {
	return fmt.Sprintf("replay diverged at instruction %d: %s", e.At, e.Msg)
}

// journal records (w set) or replays (r set) a machine's observations.
// It is the console input's gate, so keys reach the program only when it
// looks for them, at an instruction count that can be noted.
type journal struct {
	m    *Machine
	w    JournalWriter
	r    JournalReader
	next JournalEvent
	have bool // next holds the next event
	eof  bool // r is exhausted
	// pullAt is the instruction count of the last look at the input
	// queue. Only the first look at a count may admit keys, so a replay
	// admits them at the same look as the recording did.
	pullAt uint64
	err    error // divergence, or the reader failing
	endReq bool  // EndReplay was asked for
	// Real-time pacing of a replay (Machine.ReplaySpeed).
	paceFrom time.Time // the first tick's clock
	paceWall time.Time // when it was replayed
}

// Record starts a journal of the run in w, with the program's clock
// starting at start, in start's time zone for the whole run as a replay
// must. Call it before Run; a recording keeps start for the replay.
func (m *Machine) Record(w JournalWriter, start time.Time) {
	m.SetClock(start)
	m.jr = &journal{m: m, w: w}
	if m.Console.In != nil {
		m.Console.In.setGate(m.jr)
	}
}

// Journaled reports whether the run is being recorded or replayed.
func (m *Machine) Journaled() bool { return m.jr != nil }

// Replay runs the program from the journal r of a run recorded from
// start (the start given to Record), in place of the host's clock
// and the keyboard: Console.In takes no keys while replaying. Call it
// before Run.
func (m *Machine) Replay(r JournalReader, start time.Time) {
	m.loc = start.Location()
	m.clock = start
	m.updateTicks()
	m.jr = &journal{m: m, r: r}
	m.idle.replay = true
	if m.Console.In == nil {
		m.Console.In = NewInput()
		if m.local.In == nil {
			m.local.In = m.Console.In
		}
	}
	m.Console.In.setGate(m.jr)
}

// Replaying reports whether the machine is replaying a journal.
func (m *Machine) Replaying() bool { return m.jr != nil && m.jr.r != nil }

// EndReplay ends a replay at the next batch boundary, as if its journal
// ended there. Call it on the machine's goroutine (from an event log
// hook, say), so the point is deterministic.
func (m *Machine) EndReplay() {
	if m.Replaying() {
		m.jr.endReq = true
	}
}

// GoLive ends a replay and hands the program the host's clock and
// Console.In's keys from here on: play from here. Call it from
// ReplayDone. The clock carries on from the replayed time.
func (m *Machine) GoLive() {
	if !m.Replaying() {
		return
	}
	m.jr = nil
	m.idle.replay = false
	in := m.Console.In
	in.mu.Lock()
	in.held = nil // typed while watching the replay: not for the game
	in.mu.Unlock()
	in.setGate(nil)
	m.clockOff = m.clock.Sub(time.Now())
	m.lastTick = time.Now()
}

// SetClock makes the program's clock read t now and run on with the
// host's from there, in t's time zone: a machine on a calendar of its
// own (a game whose days were moved on). Call it before Run; Record and
// Replay set the clock themselves, from their start.
func (m *Machine) SetClock(t time.Time) {
	m.loc = t.Location()
	m.clock = t
	m.clockOff = t.Sub(time.Now())
	m.updateTicks()
}

// Advance moves the program's clock on by d from its next timer tick,
// as if d had passed: to skip a wait no one needs to sit through. The
// tick that applies it is journaled like any other, so a replay sees
// the jump at the same point without calling Advance itself.
func (m *Machine) Advance(d time.Duration) {
	if !m.Replaying() {
		m.clockOff += d
	}
}

// Now is the time the program sees. It moves at timer ticks, as DOS's
// clock did.
func (m *Machine) Now() time.Time { return m.clock }

// put records an event. A failing writer stops the recording, not the
// game.
func (j *journal) put(e JournalEvent) {
	if j.w == nil {
		return
	}
	if err := j.w.Put(e); err != nil {
		log.Error("journal write failed; recording stopped", "err", err)
		j.w = nil
	}
}

// peek loads the next event to replay; false at the end.
func (j *journal) peek() bool {
	if j.have || j.eof {
		return j.have
	}
	e, err := j.r.Next()
	switch {
	case err == io.EOF:
		j.eof = true
	case err != nil:
		j.eof = true
		j.fail(fmt.Sprintf("reading the journal: %v", err))
	default:
		j.next, j.have = e, true
	}
	return j.have
}

// take returns the next event if it is of kind and due now.
func (j *journal) take(kind byte) (JournalEvent, bool) {
	if !j.peek() || j.next.Kind != kind || j.next.At != j.m.CPU.Cycles {
		return JournalEvent{}, false
	}
	j.have = false
	return j.next, true
}

func (j *journal) fail(msg string) {
	if j.err == nil {
		j.err = &DivergedError{At: j.m.CPU.Cycles, Msg: msg}
	}
}

// admit is the input gate (see Input.lock).
func (j *journal) admit(in *Input) {
	at := j.m.CPU.Cycles
	if at == j.pullAt {
		return
	}
	j.pullAt = at
	if j.r == nil {
		hangUp := in.hungUp && !in.closed
		if len(in.held) == 0 && !hangUp {
			return
		}
		keys := in.held
		in.held = nil
		in.show(keys, hangUp)
		j.put(JournalEvent{Kind: JKeys, At: at, Keys: keys, Closed: hangUp})
		return
	}
	if e, ok := j.take(JKeys); ok {
		in.show(e.Keys, e.Closed)
	}
}

// observe passes a value the program reads from the host through the
// journal: noted when recording, replaced by the noted one in a replay.
func (m *Machine) observe(kind byte, v uint32) uint32 {
	j := m.jr
	switch {
	case j == nil:
		return v
	case j.r == nil:
		j.put(JournalEvent{Kind: kind, At: m.CPU.Cycles, Val: v})
		return v
	}
	e, ok := j.take(kind)
	if !ok {
		j.fail(fmt.Sprintf("the program read a value (kind %d) the recording did not", kind))
		return v
	}
	return e.Val
}

// ipCheck is the program's position, noted with each tick.
func (m *Machine) ipCheck() uint32 {
	return uint32(m.CPU.S[cpu.CS])<<16 | uint32(m.CPU.IP)
}

// replayTick takes a tick due now, if any, pacing the replay to the
// recorded time when ReplaySpeed is set.
func (m *Machine) replayTick() (time.Time, bool) {
	j := m.jr
	e, ok := j.take(JTick)
	if !ok {
		return time.Time{}, false
	}
	if e.Val != m.ipCheck() {
		j.fail(fmt.Sprintf("at a tick the program is at %08X, recorded at %08X", m.ipCheck(), e.Val))
	}
	now := time.Unix(0, e.Time).In(m.loc)
	if m.ReplaySpeed > 0 {
		if j.paceWall.IsZero() {
			j.paceFrom, j.paceWall = now, time.Now()
		}
		due := j.paceWall.Add(time.Duration(float64(now.Sub(j.paceFrom)) / m.ReplaySpeed))
		if d := time.Until(due); d > 0 {
			time.Sleep(d)
			m.idle.asleep += d
		}
	}
	return now, true
}

// batchLen is how many instructions to run before the next boundary: a
// replay stops at its next event's count, so a tick lands exactly. ok
// is false when the replay is over (its journal ended, or EndReplay).
func (m *Machine) batchLen() (n int, ok bool) {
	const batch = 4096
	j := m.jr
	if j == nil || j.r == nil {
		return batch, true
	}
	if j.endReq || j.err != nil || !j.peek() {
		return 0, false
	}
	now := m.CPU.Cycles
	switch {
	case j.next.Kind == JEnd && j.next.At <= now:
		return 0, false
	case j.next.At <= now:
		j.fail(fmt.Sprintf("an event (kind %d) recorded at %d was not taken", j.next.Kind, j.next.At))
		return 0, false
	}
	return int(min(j.next.At-now, batch)), true
}

// replayOver ends a replay that ran out (see batchLen): ReplayDone may
// take the machine live, else Run stops.
func (m *Machine) replayOver() error {
	if err := m.jr.err; err != nil {
		return err
	}
	if m.ReplayDone != nil {
		m.ReplayDone()
	}
	if m.Replaying() {
		return ErrReplayEnd
	}
	return nil
}

// journalEnd closes the journal when Run returns: a recording notes the
// end, and a replay checks the program ended where the recording did.
func (m *Machine) journalEnd(err error) error {
	j := m.jr
	if j == nil {
		return err
	}
	var exit *ErrExit
	exited := errors.As(err, &exit)
	if j.r == nil {
		v := uint32(1)
		if exited {
			v = 0
		}
		j.put(JournalEvent{Kind: JEnd, At: m.CPU.Cycles, Val: v})
		return err
	}
	if !exited {
		return err
	}
	if j.err != nil {
		return j.err
	}
	if !j.peek() || j.next.Kind != JEnd || j.next.At != m.CPU.Cycles || j.next.Val != 0 {
		j.fail("the program exited where the recording did not")
		return j.err
	}
	return err
}

// fileDateTime is a host file's time in DOS format as the program reads
// it. Host file times are not part of a recording's snapshot, so a
// journal notes each read.
func (m *Machine) fileDateTime(t time.Time) (tm, date uint16) {
	tm, date = dosDateTime(t)
	v := m.observe(JFileTime, uint32(date)<<16|uint32(tm))
	return uint16(v), uint16(v >> 16)
}
