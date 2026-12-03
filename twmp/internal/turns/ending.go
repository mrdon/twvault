package turns

import (
	"bytes"
	"encoding/json"
	"sync"

	"github.com/mrdon/twvault/internal/events"
	_ "github.com/mrdon/twvault/internal/events/decoders" // 1.03d's decoder for the event stream
	"github.com/mrdon/twvault/twmp/internal/play"
)

// The turn follows its game's event stream (docs/events.md) for what the
// web app says when the call ends: the player's turns left, and whether
// the game threw them out. It reads only the L2 events of the player's
// own session (status, notice), so it knows only what they were shown.

// ending reads event lines as the game writes them.
type ending struct {
	mu   sync.Mutex
	buf  []byte
	last play.Ending
}

func (e *ending) Write(p []byte) (int, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.buf = append(e.buf, p...)
	for {
		i := bytes.IndexByte(e.buf, '\n')
		if i < 0 {
			break
		}
		e.event(e.buf[:i])
		e.buf = e.buf[i+1:]
	}
	if len(e.buf) == 0 {
		e.buf = nil // don't hold on to a large turn's line
	}
	return len(p), nil
}

func (e *ending) event(line []byte) {
	var ev struct {
		Type  string `json:"type"`
		Turns *int   `json:"turns"`
		Kind  string `json:"kind"`
	}
	if json.Unmarshal(line, &ev) != nil {
		return
	}
	switch {
	case ev.Type == events.TypeStatus || ev.Type == events.TypeSector:
		// Still flying: a destruction reported by mail at login (while
		// they were away) didn't end this call.
		e.last.Destroyed = false
		if ev.Turns != nil {
			e.last.TurnsLeft, e.last.HasTurns = *ev.Turns, true
		}
	case ev.Type == events.TypeNotice && ev.Kind == "ship_destroyed":
		// The game ending right after (nothing more shown) is it
		// throwing the player out.
		e.last.Destroyed = true
	}
}

func (e *ending) get() play.Ending {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.last
}

// Ending is how the game ended for the player (play.Ender).
func (t *Turn) Ending() play.Ending { return t.end.get() }

// followEvents has the game write its event stream to the turn's ending.
func (t *Turn) followEvents() {
	t.gs.Events = events.New(&t.end, events.Options{})
}
