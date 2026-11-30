//go:build js && wasm

package main

import (
	"sync"
	"time"

	tterm "github.com/mrdon/twvault/internal/term"
)

// Output batching. Doors write a byte or a few at a time (each a UART
// transmit), and every call into JS — and every postMessage to the page —
// has a fixed cost, so output is gathered and sent in chunks: when a chunk
// is big, when it has waited a while, or shortly after the last write.
const (
	flushSize  = 8 << 10
	flushAge   = 30 * time.Millisecond
	flushDelay = 8 * time.Millisecond
)

// outBuffer turns the game's CP437/ANSI output into UTF-8 with VGA colours
// (internal/term.Filter) and hands it to send in batches. Without the
// filter it batches text that is already UTF-8 (a rendered local screen).
type outBuffer struct {
	send func(string)

	mu      sync.Mutex
	f       *tterm.Filter
	buf     []byte
	first   time.Time // when buf became non-empty
	pending bool      // a delayed flush is scheduled
}

func newOutBuffer(send func(string)) *outBuffer {
	return &outBuffer{send: send, f: tterm.NewFilter()}
}

func newRawBuffer(send func(string)) *outBuffer { return &outBuffer{send: send} }

func (o *outBuffer) Write(p []byte) (int, error) {
	o.mu.Lock()
	if len(o.buf) == 0 {
		o.first = time.Now()
	}
	if o.f != nil {
		o.buf = append(o.buf, o.f.Write(p)...)
	} else {
		o.buf = append(o.buf, p...)
	}
	// A busy emulator doesn't yield to timers, so check age inline too.
	if len(o.buf) >= flushSize || time.Since(o.first) >= flushAge {
		text := o.take()
		o.mu.Unlock()
		o.send(text)
		return len(p), nil
	}
	if !o.pending {
		o.pending = true
		time.AfterFunc(flushDelay, o.Flush)
	}
	o.mu.Unlock()
	return len(p), nil
}

// take empties the buffer; o.mu must be held.
func (o *outBuffer) take() string {
	text := string(o.buf)
	o.buf = o.buf[:0]
	return text
}

// Flush sends anything buffered now.
func (o *outBuffer) Flush() {
	o.mu.Lock()
	o.pending = false
	if len(o.buf) == 0 {
		o.mu.Unlock()
		return
	}
	text := o.take()
	o.mu.Unlock()
	o.send(text)
}
