package events

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"

	"golang.org/x/text/encoding/charmap"
)

// Limits on the input channel, so a runaway helper cannot queue the
// game a novel.
const (
	MaxSendKeys = 1024 // bytes in one send
	MaxSends    = 64   // sends queued and not yet typed
	maxErrLine  = 200  // how much of a bad line an error event repeats
)

// queued is an accepted send waiting for the game to wait for input.
type queued struct {
	id   string
	keys []byte // CP437
}

// SetInput has the log type keys into the game with f (the session's
// input queue), so it can deliver sends. Without it sends stay queued.
func (l *Log) SetInput(f func([]byte)) {
	if l == nil {
		return
	}
	l.mu.Lock()
	l.input = f
	l.mu.Unlock()
}

// Command takes one line of the input channel (a JSON command, see
// docs/events.md). A line that is not a valid command gets an error
// event. Blank lines are ignored.
func (l *Log) Command(line []byte) {
	if l == nil {
		return
	}
	line = bytes.TrimSpace(line)
	if len(line) == 0 {
		return
	}
	var c struct {
		Type string  `json:"type"`
		ID   string  `json:"id"`
		Keys *string `json:"keys"`
	}
	if err := json.Unmarshal(line, &c); err != nil {
		l.reject("", "not a JSON object: "+err.Error(), line)
		return
	}
	switch c.Type {
	case TypeSend:
		if c.Keys == nil {
			l.reject(c.ID, "send without keys", line)
			return
		}
		l.Send(Send{Type: TypeSend, ID: c.ID, Keys: *c.Keys})
	case "":
		l.reject(c.ID, "command without a type", line)
	default:
		l.reject(c.ID, fmt.Sprintf("unknown command type %q", c.Type), line)
	}
}

// Send queues keys to be typed the next time the game waits for input
// with nothing pending (see docs/events.md). A rejected send gets an
// error event, and the error is returned too.
func (l *Log) Send(s Send) error {
	if l == nil {
		return errors.New("no event log")
	}
	keys, err := charmap.CodePage437.NewEncoder().Bytes([]byte(s.Keys))
	switch {
	case err != nil:
		err = errors.New("keys has a character CP437 cannot type")
	case len(keys) == 0:
		err = errors.New("keys is empty")
	case len(keys) > MaxSendKeys:
		err = fmt.Errorf("keys is longer than %d", MaxSendKeys)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.exited {
		return errors.New("the game has exited")
	}
	if err == nil && len(l.sends) >= MaxSends {
		err = fmt.Errorf("%d sends are already queued", MaxSends)
	}
	if err != nil {
		l.emit(TypeError, &CmdError{ID: s.ID, Error: err.Error()})
		return err
	}
	l.sends = append(l.sends, queued{id: s.ID, keys: keys})
	return nil
}

// reject writes an error event for a bad command line.
func (l *Log) reject(id, msg string, line []byte) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.exited {
		return
	}
	if len(line) > maxErrLine {
		line = line[:maxErrLine]
	}
	l.emit(TypeError, &CmdError{ID: id, Error: msg, Line: string(bytes.ToValidUTF8(line, []byte("?")))})
}

// nextSend takes the next queued send if it can be typed now: the game
// is waiting (only Waiting calls this), no earlier send is unanswered,
// and nothing is pending, so a helper's keys never land in the middle of
// output or of a line the player is typing. Called with the lock held;
// the caller types the keys with the returned func after unlocking.
func (l *Log) nextSend() ([]byte, func([]byte)) {
	if l.input == nil || l.inFlight || len(l.sends) == 0 || l.exited ||
		l.out.Len() > 0 || l.keys.Len() > 0 {
		return nil, nil
	}
	q := l.sends[0]
	l.sends = l.sends[1:]
	l.inFlight, l.replyTo = true, q.id
	return q.keys, l.input
}
