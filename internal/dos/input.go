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
	buf    []uint32 // see the entry flags below
	notify chan struct{}
	closed bool
	tap    func([]byte) // sees every keystroke queued (SetTap)
}

// SetTap has f called with the bytes of every keystroke queued from now
// on (nil to stop). Extended keys without an ASCII code are left out.
func (in *Input) SetTap(f func([]byte)) {
	in.mu.Lock()
	in.tap = f
	in.mu.Unlock()
}

// Queue entry flags. An entry without either flag is a plain byte.
const (
	entryKey  = 1 << 16 // low 16 bits are a BIOS key word
	entryScan = 1 << 17 // low 8 bits are the scan code half of an extended key
)

// NewInput returns an empty input queue.
func NewInput() *Input { return &Input{notify: make(chan struct{}, 1)} }

// Write queues keystrokes. It never blocks.
func (in *Input) Write(p []byte) (int, error) {
	in.mu.Lock()
	for _, b := range p {
		in.buf = append(in.buf, uint32(b))
	}
	tap := in.tap
	in.mu.Unlock()
	if tap != nil {
		tap(p)
	}
	in.signal()
	return len(p), nil
}

// WriteKeys queues BIOS keystrokes (AX words as INT 16h returns them).
func (in *Input) WriteKeys(keys ...uint16) {
	in.mu.Lock()
	var ascii []byte
	for _, k := range keys {
		in.buf = append(in.buf, entryKey|uint32(k))
		if byte(k) != 0 {
			ascii = append(ascii, byte(k))
		}
	}
	tap := in.tap
	in.mu.Unlock()
	if tap != nil && len(ascii) > 0 {
		tap(ascii)
	}
	in.signal()
}

// Close marks the input as finished (the user disconnected).
func (in *Input) Close() {
	in.mu.Lock()
	in.closed = true
	in.mu.Unlock()
	in.signal()
}

// Closed reports whether Close was called.
func (in *Input) Closed() bool {
	in.mu.Lock()
	defer in.mu.Unlock()
	return in.closed
}

// Notify returns a channel that is signalled after keys are queued or the
// input is closed, for consumers outside a DOS Machine.
func (in *Input) Notify() <-chan struct{} { return in.notify }

// TakeBytes removes and returns every queued keystroke as plain bytes
// (BIOS keys without an ASCII code are dropped), for consumers that take
// a byte stream, like a telnet connection would deliver.
func (in *Input) TakeBytes() []byte {
	in.mu.Lock()
	defer in.mu.Unlock()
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

func (in *Input) signal() {
	select {
	case in.notify <- struct{}{}:
	default:
	}
}

// peek returns the next character byte without consuming it. An extended
// key (ASCII 0) reads as 0.
func (in *Input) peek() (byte, bool) {
	in.mu.Lock()
	defer in.mu.Unlock()
	if len(in.buf) == 0 {
		return 0, false
	}
	return byte(in.buf[0]), true
}

// get takes the next character byte. Like DOS, an extended key reads as
// 0 and leaves its scan code to be read by the next get.
func (in *Input) get() (byte, bool) {
	in.mu.Lock()
	defer in.mu.Unlock()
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
	in.mu.Lock()
	defer in.mu.Unlock()
	if len(in.buf) > 0 && in.buf[0]&entryScan != 0 {
		in.buf = in.buf[1:]
	}
}

// dropPlainIf discards the next entry if it is a plain byte matching f.
// It reports whether there was any entry to look at.
func (in *Input) dropPlainIf(f func(byte) bool) bool {
	in.mu.Lock()
	defer in.mu.Unlock()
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
	in.mu.Lock()
	defer in.mu.Unlock()
	if len(in.buf) == 0 {
		return 0, false
	}
	return entryWord(in.buf[0]), true
}

// getKey takes the next keystroke as a BIOS key word.
func (in *Input) getKey() (uint16, bool) {
	in.mu.Lock()
	defer in.mu.Unlock()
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

// wait blocks until input arrives or d elapses.
func (in *Input) wait(d time.Duration) {
	if _, ok := in.peek(); ok {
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
	if t.typeScripted(in) || t.batch {
		return
	}
	in.wait(5 * time.Millisecond)
}

func (t *idleTracker) reset() {
	t.emptyPolls, t.blockedSince, t.waiting = 0, time.Time{}, false
}

func (t *idleTracker) wait(in *Input, d time.Duration) {
	if in == nil {
		time.Sleep(d)
		return
	}
	in.wait(d)
}
