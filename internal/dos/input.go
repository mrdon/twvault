package dos

import (
	"sync"
	"time"
)

// Input is a thread-safe keystroke queue feeding a Machine's console.
//
// Bytes written with Write are plain characters (the BIOS keyboard makes
// up a scan code for them). Keys queued with WriteKeys are full BIOS
// keystrokes (scan code in the high byte, ASCII in the low), as a local
// keyboard produces; see keys.go.
type Input struct {
	mu     sync.Mutex
	buf    []uint32 // what the program can read; see the entry flags below
	notify chan struct{}
	closed bool         // the program can see the hang-up
	hungUp bool         // Close was called
	tap    func([]byte) // sees every keystroke queued (SetTap)

	// gate, when set, decides when queued keys reach the program: they
	// wait in held until the program next looks at the queue, so a
	// session journal (journal.go) can note, or replay, the instruction
	// at which each one arrived. tapq holds the bytes of keys that
	// reached the program since it last looked, for the tap.
	gate inputGate
	held []uint32
	tapq []byte

	// mouse holds mouse reports (entryMouse) that reached the program,
	// apart from the keys, for the mouse driver (mouse.go).
	mouse []uint32
}

// inputGate lets queued keys through to the program. admit is called,
// with the queue locked, each time the program looks at the queue.
type inputGate interface{ admit(in *Input) }

// SetTap has f called with the bytes of every keystroke the program
// can read from now on (nil to stop), when the program next looks at
// the queue, gate or none. Extended keys without an ASCII code are left
// out.
func (in *Input) SetTap(f func([]byte)) {
	in.mu.Lock()
	in.tap = f
	in.mu.Unlock()
}

// setGate puts the queue behind g (nil: none). Keys held back by the
// previous gate are let through.
func (in *Input) setGate(g inputGate) {
	in.lock()
	if in.gate != nil {
		in.show(in.held, in.hungUp && !in.closed)
		in.held = nil
	} else if g != nil && len(in.buf) > 0 {
		// Keys queued before the gate and not read yet (typed ahead of a
		// recording, or a helper's while the game was starting) go
		// behind it too, so a journal notes when the program sees them;
		// a replay starts with an empty queue and would never have them.
		// The tap sees them when the gate lets them through, as in a
		// replay, not now as well.
		in.held, in.buf = in.buf, nil
		in.tapq = nil
	}
	in.gate = g
	in.unlock()
}

// lock locks the queue for the program to look at it, letting through
// what the gate allows.
func (in *Input) lock() {
	in.mu.Lock()
	if in.gate != nil {
		in.gate.admit(in)
	}
}

// unlock unlocks the queue, then gives the tap what the gate let
// through (outside the lock: the tap may lock an event log, which locks
// in the other order to type a helper's keys).
func (in *Input) unlock() {
	tap, p := in.tap, in.tapq
	in.tapq = nil
	in.mu.Unlock()
	if tap != nil && len(p) > 0 {
		tap(p)
	}
}

// show makes entries (and a hang-up) visible to the program. Called by
// gates with the queue locked.
func (in *Input) show(entries []uint32, hangUp bool) {
	for _, e := range entries {
		if e&entryMouse != 0 {
			in.mouse = append(in.mouse, e)
			continue
		}
		in.buf = append(in.buf, e)
		if e&entryKey == 0 || byte(e) != 0 {
			in.tapq = append(in.tapq, byte(e))
		}
	}
	if hangUp {
		in.closed = true
	}
}

// Queue entry flags. An entry without either flag is a plain byte.
const (
	entryKey   = 1 << 16 // low 16 bits are a BIOS key word
	entryScan  = 1 << 17 // low 8 bits are the scan code half of an extended key
	entryMouse = 1 << 18 // a MouseEvent: column, row<<7, buttons<<12
)

// NewInput returns an empty input queue.
func NewInput() *Input { return &Input{notify: make(chan struct{}, 1)} }

// Write queues keystrokes. It never blocks.
func (in *Input) Write(p []byte) (int, error) {
	e := make([]uint32, len(p))
	for i, b := range p {
		e[i] = uint32(b)
	}
	in.queue(e)
	return len(p), nil
}

// WriteKeys queues BIOS keystrokes (AX words as INT 16h returns them).
func (in *Input) WriteKeys(keys ...uint16) {
	e := make([]uint32, len(keys))
	for i, k := range keys {
		e[i] = entryKey | uint32(k)
	}
	in.queue(e)
}

// WriteMouse queues a mouse report from the terminal. Like keys, it
// reaches the program through the gate, so a journal records it.
func (in *Input) WriteMouse(ev MouseEvent) {
	e := entryMouse | uint32(min(max(ev.Col, 0), 127)) |
		uint32(min(max(ev.Row, 0), 31))<<7 | uint32(ev.Buttons&7)<<12
	in.queue([]uint32{e})
}

// takeMouse takes the mouse reports that have reached the program.
func (in *Input) takeMouse() []MouseEvent {
	in.lock()
	defer in.unlock()
	if len(in.mouse) == 0 {
		return nil
	}
	evs := make([]MouseEvent, len(in.mouse))
	for i, e := range in.mouse {
		evs[i] = MouseEvent{Col: int(e & 0x7F), Row: int(e >> 7 & 0x1F), Buttons: byte(e >> 12 & 7)}
	}
	in.mouse = in.mouse[:0]
	return evs
}

// queue adds entries. The tap sees them at the program's next look,
// not now: keys queued just before a gate is set would otherwise be
// tapped twice, now and when the gate lets them through, and a
// recording's event stream would differ from its replay's.
func (in *Input) queue(e []uint32) {
	in.mu.Lock()
	if in.gate != nil {
		in.held = append(in.held, e...)
	} else {
		in.show(e, false)
	}
	in.mu.Unlock()
	in.signal()
}

// Close marks the input as finished (the user disconnected).
func (in *Input) Close() {
	in.mu.Lock()
	in.hungUp = true
	if in.gate == nil {
		in.closed = true
	}
	in.mu.Unlock()
	in.signal()
}

// Closed reports whether Close was called.
func (in *Input) Closed() bool {
	in.mu.Lock()
	defer in.mu.Unlock()
	return in.hungUp
}

// closedSeen reports whether the program can see that the input was
// closed (behind a gate, it sees it once the gate lets it through).
func (in *Input) closedSeen() bool {
	in.lock()
	defer in.unlock()
	return in.closed
}

// Notify returns a channel that is signalled after keys are queued or the
// input is closed, for consumers outside a DOS Machine.
func (in *Input) Notify() <-chan struct{} { return in.notify }

// TakeBytes removes and returns every queued keystroke as plain bytes
// (BIOS keys without an ASCII code are dropped), for consumers that take
// a byte stream, like a telnet connection would deliver.
func (in *Input) TakeBytes() []byte {
	in.lock()
	defer in.unlock()
	var out []byte
	for _, e := range in.buf {
		if e&entryScan != 0 || (e&entryKey != 0 && byte(e) == 0) {
			continue
		}
		out = append(out, byte(e))
	}
	in.buf = nil
	return out
}

// Wake ends a host sleep of the program waiting for input without
// queueing a key, for a helper that has something for the machine to
// pick up at its next wait (an event log's queued send). The program
// sees nothing: the sleep is the host's, and it polls as it would have.
func (in *Input) Wake() { in.signal() }

func (in *Input) signal() {
	select {
	case in.notify <- struct{}{}:
	default:
	}
}

// peek returns the next character byte without consuming it. An extended
// key (ASCII 0) reads as 0.
func (in *Input) peek() (byte, bool) {
	in.lock()
	defer in.unlock()
	if len(in.buf) == 0 {
		return 0, false
	}
	return byte(in.buf[0]), true
}

// get takes the next character byte. Like DOS, an extended key reads as
// 0 and leaves its scan code to be read by the next get.
func (in *Input) get() (byte, bool) {
	in.lock()
	defer in.unlock()
	if len(in.buf) == 0 {
		return 0, false
	}
	e := in.buf[0]
	if e&entryKey != 0 && byte(e) == 0 {
		in.buf[0] = entryScan | e>>8&0xFF
		return 0, true
	}
	in.buf = in.buf[1:]
	return byte(e), true
}

// dropScan discards the scan code half of an extended key whose 0 byte
// was just read by get (line editors ignore extended keys).
func (in *Input) dropScan() {
	in.lock()
	defer in.unlock()
	if len(in.buf) > 0 && in.buf[0]&entryScan != 0 {
		in.buf = in.buf[1:]
	}
}

// dropPlainIf discards the next entry if it is a plain byte matching f.
// It reports whether there was any entry to look at.
func (in *Input) dropPlainIf(f func(byte) bool) bool {
	in.lock()
	defer in.unlock()
	if len(in.buf) == 0 {
		return false
	}
	if e := in.buf[0]; e&(entryKey|entryScan) == 0 && f(byte(e)) {
		in.buf = in.buf[1:]
	}
	return true
}

// peekKey returns the next keystroke as a BIOS key word.
func (in *Input) peekKey() (uint16, bool) {
	in.lock()
	defer in.unlock()
	if len(in.buf) == 0 {
		return 0, false
	}
	return entryWord(in.buf[0]), true
}

// getKey takes the next keystroke as a BIOS key word.
func (in *Input) getKey() (uint16, bool) {
	in.lock()
	defer in.unlock()
	if len(in.buf) == 0 {
		return 0, false
	}
	e := in.buf[0]
	in.buf = in.buf[1:]
	return entryWord(e), true
}

func entryWord(e uint32) uint16 {
	switch {
	case e&entryKey != 0:
		return uint16(e)
	case e&entryScan != 0:
		return uint16(e&0xFF) << 8 // half-read extended key
	}
	return keyWord(byte(e))
}

// wait blocks until input arrives or d elapses. It does not open the
// gate: whether the host slept must not change what the program sees.
func (in *Input) wait(d time.Duration) {
	in.mu.Lock()
	ready := len(in.buf) > 0 || len(in.held) > 0
	in.mu.Unlock()
	if ready {
		return
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-in.notify:
	case <-t.C:
	}
}

// idleTracker throttles programs that busy-poll for keystrokes: after a run
// of empty polls with no other work in between, it sleeps (waking
// immediately on input) so an idle game doesn't burn a whole host core.
// Programs that poll between units of real work (e.g. checking for a
// keypress after every character drawn) must not be slowed, so any other
// service call counts as activity and resets the run.
type idleTracker struct {
	batch      bool      // never sleep on empty polls
	script     []byte    // keys to type once the program waits for input
	quietSince time.Time // when activity was last seen (or a key typed)
	// blockedSince is when the program started waiting in a blocking
	// keyboard read with nothing to read (zero when not waiting).
	blockedSince time.Time
	emptyPolls   int
	activity     uint64 // bumped by non-polling service calls
	seen         uint64 // activity at the previous poll
	// waiting is set once the program looks to be waiting for input,
	// and cleared by real work or a keystroke read.
	waiting bool
	// slept is set when the host slept, so the run loop sees to the
	// clock before running on.
	slept bool
	// replay: a journal stands in for the keyboard and the clock, so
	// there is nothing to wait for (journal.go).
	replay bool
	// asleep is the total time the host slept for the program, which
	// the throttle doesn't count as busy.
	asleep time.Duration
	// onWait, if set, is called each time the program is seen waiting
	// for input (Machine.New sets it to tell the event log).
	onWait func()
}

// active records that the program did real work.
func (t *idleTracker) active() { t.activity++; t.waiting = false }

const idlePollThreshold = 20

// poll records a keyboard poll; call it when a poll found no input.
// Once the program looks idle, a pending scripted key is typed, or else the
// host sleeps briefly (unless in batch mode).
func (t *idleTracker) poll(in *Input) {
	if in == nil {
		return
	}
	if _, ok := in.peek(); ok {
		t.emptyPolls = 0
		return
	}
	if t.activity != t.seen {
		t.seen = t.activity
		t.emptyPolls = 0
		if len(t.script) > 0 {
			t.quietSince = time.Now()
		}
		return
	}
	t.emptyPolls++
	if t.emptyPolls < idlePollThreshold {
		return
	}
	t.waiting = true
	if t.onWait != nil {
		t.onWait()
		if _, ok := in.peek(); ok {
			return // the event log typed a queued command
		}
	}
	if t.typeScripted(in) || t.batch || t.replay {
		return
	}
	t.sleep(in, 5*time.Millisecond)
	t.slept = true
}

func (t *idleTracker) reset() {
	t.emptyPolls, t.blockedSince, t.waiting = 0, time.Time{}, false
}

func (t *idleTracker) wait(in *Input, d time.Duration) {
	if t.replay {
		return
	}
	t.slept = true
	t.sleep(in, d)
}

// sleep waits up to d for input (or just d, with no input), counting the
// time in asleep.
func (t *idleTracker) sleep(in *Input, d time.Duration) {
	start := time.Now()
	if in == nil {
		time.Sleep(d)
	} else {
		in.wait(d)
	}
	t.asleep += time.Since(start)
}
