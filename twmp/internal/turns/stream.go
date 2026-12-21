package turns

import (
	"bytes"
	"io"
	"sync"

	"github.com/mrdon/twvault/internal/log"
)

// A turn offers its event stream and input channel to one client (the
// web app's helper), the same seam as twvault's --events-out and
// --events-in: the helper is a client of the turn, never part of it.

// maxTapBuffer bounds the stream kept for a client that isn't reading.
// A reader keeps it near empty; a turn's whole stream is a few MB.
const maxTapBuffer = 32 << 20

// eventTap keeps the event stream from the start of the turn until a
// client reads it, so the client sees the stream's start event and
// everything after, however late it attaches.
type eventTap struct {
	mu     sync.Mutex
	cond   *sync.Cond
	buf    []byte
	closed bool // no more events: Read returns EOF once buf is empty
	off    bool // nobody will read: writes are dropped
	taken  bool
	// muted drops all but the stream's start while a resumed call
	// catches up (resume.go): a client wants where the game is now,
	// not the replay of how it got there.
	muted bool
	// While muted: the partial line, and the catch-up's last turn with
	// its events up to turn_end, given to the client on unmute. Without
	// it a helper never learns the game waits at its command prompt
	// (the game says nothing more until the player types), so it shows
	// not ready for as long as the player waits.
	part, last []byte
	lastDone   bool
}

// maxLastTurn bounds the last turn kept while muted.
const maxLastTurn = 1 << 20

func newEventTap() *eventTap {
	t := &eventTap{}
	t.cond = sync.NewCond(&t.mu)
	return t
}

// Write takes the event stream. It never blocks or fails: the game
// must not wait on a client.
func (t *eventTap) Write(p []byte) (int, error) {
	// Always the whole of p taken: a short count is an error to the
	// io.MultiWriter this sits in, which then skips the writers after it.
	n := len(p)
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.off || t.closed {
		return n, nil
	}
	if t.muted {
		p = t.keepLast(p)
		if len(p) == 0 {
			return n, nil
		}
	}
	if len(t.buf)+len(p) > maxTapBuffer {
		// A client this far behind has stopped reading: end its stream
		// rather than the game's memory.
		log.Warn("twmp: event stream client fell behind; ending its stream")
		t.off, t.closed, t.buf = true, true, nil
		t.cond.Broadcast()
		return n, nil
	}
	t.buf = append(t.buf, p...)
	t.cond.Broadcast()
	return n, nil
}

// keepLast takes muted events, by line: the stream's start passes (it
// is returned), the last turn and what follows it to its turn_end are
// kept for unmute, the rest is dropped.
func (t *eventTap) keepLast(p []byte) []byte {
	var pass []byte
	t.part = append(t.part, p...)
	for {
		i := bytes.IndexByte(t.part, '\n')
		if i < 0 {
			break
		}
		line := t.part[:i+1]
		switch {
		case bytes.Contains(line, []byte(`"type":"start"`)):
			pass = append(pass, line...)
		case bytes.Contains(line, []byte(`"type":"turn"`)):
			t.last, t.lastDone = append([]byte(nil), line...), false
		case t.last != nil && !t.lastDone && len(t.last)+len(line) <= maxLastTurn:
			t.last = append(t.last, line...)
			t.lastDone = bytes.Contains(line, []byte(`"type":"turn_end"`))
		}
		t.part = t.part[i+1:]
	}
	if len(t.part) > maxLastTurn {
		t.part = nil // no line is this long; drop it
	}
	return pass
}

// Read blocks until there are events, or returns io.EOF after the last.
func (t *eventTap) Read(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for len(t.buf) == 0 && !t.closed {
		t.cond.Wait()
	}
	if len(t.buf) == 0 {
		return 0, io.EOF
	}
	n := copy(p, t.buf)
	t.buf = t.buf[n:]
	if len(t.buf) == 0 {
		t.buf = nil // let a large buffer go
	}
	return n, nil
}

// take hands the stream to its one reader; false if it was taken.
func (t *eventTap) take() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.taken || t.off {
		return false
	}
	t.taken = true
	return true
}

// mute and unmute drop the stream for a while.
func (t *eventTap) mute()   { t.setMuted(true) }
func (t *eventTap) unmute() { t.setMuted(false) }

func (t *eventTap) setMuted(on bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.muted && !on && !t.off && !t.closed && t.last != nil {
		// Where the catch-up left the game: its last turn.
		t.buf = append(t.buf, t.last...)
		t.cond.Broadcast()
	}
	t.muted, t.part, t.last, t.lastDone = on, nil, nil, false
}

// disable drops the stream: nobody will read it.
func (t *eventTap) disable() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.off, t.buf = true, nil
}

func (t *eventTap) close() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.closed = true
	t.cond.Broadcast()
}

// Stream gives the turn's event stream and input channel to a client,
// once. A turn played through a period helper has none: the helper
// types into the game itself.
func (t *Turn) Stream() (io.Reader, func([]byte), bool) {
	if t.helper != nil || !t.tap.take() {
		return nil, nil, false
	}
	return t.tap, t.gs.Events.Command, true
}
