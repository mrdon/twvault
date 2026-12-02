//go:build js && wasm

package main

import (
	"sync"
	"time"

	"github.com/mrdon/twvault/internal/dos"
)

// escTimeout is how long a lone ESC waits to see whether it starts an
// escape sequence (an arrow or function key), as cmd/twvault does.
const escTimeout = 30 * time.Millisecond

// keyFeed types what xterm.js sends on a local PC keyboard: escape
// sequences become the BIOS keystrokes (scan codes) the key would make.
type keyFeed struct {
	in *dos.Input

	mu    sync.Mutex
	d     dos.KeyDecoder
	timer *time.Timer
}

func newKeyFeed(in *dos.Input) *keyFeed { return &keyFeed{in: in} }

func (k *keyFeed) feed(p []byte) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.timer != nil {
		k.timer.Stop()
		k.timer = nil
	}
	k.d.FeedTo(k.in, p)
	if k.d.Pending() {
		k.timer = time.AfterFunc(escTimeout, func() {
			k.mu.Lock()
			defer k.mu.Unlock()
			k.d.FlushTo(k.in)
		})
	}
}
