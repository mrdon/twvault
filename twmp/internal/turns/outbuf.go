package turns

import (
	"io"
	"sync"
)

// maxPending bounds the screen output waiting for a reader. A game
// writes faster than a slow connection drains, so the game waits once
// this much is queued: memory stays bounded whatever the guest does.
const maxPending = 256 << 10

// outBuf carries the game's screen to Read. Writes block while it is
// full, until it is drained or discarding (after a hang-up nobody reads
// any more, and a blocked game could never notice the dropped carrier).
type outBuf struct {
	mu      sync.Mutex
	cond    *sync.Cond
	buf     []byte
	closed  bool // no more output: Read returns io.EOF once drained
	discard bool // drop writes
}

func newOutBuf() *outBuf {
	b := &outBuf{}
	b.cond = sync.NewCond(&b.mu)
	return b
}

func (b *outBuf) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for len(b.buf) >= maxPending && !b.discard && !b.closed {
		b.cond.Wait()
	}
	if !b.discard && !b.closed {
		b.buf = append(b.buf, p...)
		b.cond.Broadcast()
	}
	return len(p), nil
}

func (b *outBuf) Read(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for len(b.buf) == 0 && !b.closed {
		b.cond.Wait()
	}
	if len(b.buf) == 0 {
		return 0, io.EOF
	}
	n := copy(p, b.buf)
	b.buf = b.buf[n:]
	if len(b.buf) == 0 {
		b.buf = nil // let a big burst's array go
	}
	b.cond.Broadcast()
	return n, nil
}

// dropWrites stops waiting for a reader; what is queued stays readable.
func (b *outBuf) dropWrites() {
	b.mu.Lock()
	b.discard = true
	b.cond.Broadcast()
	b.mu.Unlock()
}

// close ends the output: Read returns what is queued, then io.EOF.
func (b *outBuf) close() {
	b.mu.Lock()
	b.closed = true
	b.cond.Broadcast()
	b.mu.Unlock()
}
