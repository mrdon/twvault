package turns

import (
	"bytes"
	"encoding/json"
	"sync"

	"github.com/mrdon/twvault/internal/events"
	_ "github.com/mrdon/twvault/internal/events/decoders" // 1.03d's decoder for the event stream
)

// A call follows the game's event stream (docs/events.md) for the
// player's turns left: the game's own daily turns, from its status
// events. The play page shows them live, and the call's end stores the
// last count for My games.

// turnsWatch reads the event stream's JSON lines for status turns.
type turnsWatch struct {
	mu      sync.Mutex
	partial []byte
	left    int
	known   bool
	first   int      // the first count seen, for the turns a call used
	changed chan int // the latest count, if not yet taken
}

func newTurnsWatch() *turnsWatch { return &turnsWatch{changed: make(chan int, 1)} }

// Write takes the event stream. It never fails: the game must not stop
// over a line it can't read.
func (w *turnsWatch) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.partial = append(w.partial, p...)
	for {
		i := bytes.IndexByte(w.partial, '\n')
		if i < 0 {
			break
		}
		w.line(w.partial[:i])
		w.partial = w.partial[i+1:]
	}
	return len(p), nil
}

func (w *turnsWatch) line(b []byte) {
	if !bytes.Contains(b, []byte(`"status"`)) {
		return // most lines; skip the decode
	}
	var e struct {
		Type  string `json:"type"`
		Turns *int   `json:"turns"`
	}
	if json.Unmarshal(b, &e) != nil || e.Type != events.TypeStatus || e.Turns == nil {
		return
	}
	if w.known && w.left == *e.Turns {
		return
	}
	if !w.known {
		w.first = *e.Turns
	}
	w.left, w.known = *e.Turns, true
	select { // keep only the latest for the reader
	case <-w.changed:
	default:
	}
	w.changed <- w.left
}

// get is the last count seen.
func (w *turnsWatch) get() (int, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.left, w.known
}

// used is the turns spent since the first count seen, when known
// (callState.callLog).
func (w *turnsWatch) used() *int {
	left, first, known := w.counts()
	return callState{TurnsLeft: left, TurnsFirst: first, TurnsKnown: known}.callLog().turnsUsed
}

// counts is the last count seen, and the first.
func (w *turnsWatch) counts() (left, first int, known bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.left, w.first, w.known
}

// TurnsLeft gives the player's turns left each time the game shows a new
// count; only the latest is kept for a slow reader.
func (t *Turn) TurnsLeft() <-chan int { return t.turns.changed }

// MarkHelper notes a helper the play page runs for this call ("kelvin"
// for Kelvin Helper), for the call's log row; a period helper on the
// helper's PC is known already.
func (t *Turn) MarkHelper(name string) {
	t.mu.Lock()
	t.assist = name
	t.mu.Unlock()
	t.state.changed()
}

// callState is the call's state as it stands (callstate.go).
func (t *Turn) callState() callState {
	t.mu.Lock()
	base := t.base
	t.mu.Unlock()
	if base != nil {
		return *base // a resumed call catching up: the replay has not got there yet
	}
	c := callState{UserID: t.userID, Version: t.version, Started: t.started, Day: t.day, Ending: t.Ending()}
	c.TurnsLeft, c.TurnsFirst, c.TurnsKnown = t.turns.counts()
	t.mu.Lock()
	c.CaughtUp, c.Granted, c.Helper = t.caughtUp, t.granted, t.assist
	t.mu.Unlock()
	if t.helper != nil {
		c.Helper = t.helper.h.Key
	}
	return c
}
