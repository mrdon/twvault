package events

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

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
	id       string
	keys     []byte    // CP437
	waitFor  []string  // prompt kinds to type at; empty: any
	deadline time.Time // zero: no timeout
	act      Actor     // a named action instead of keys
	action   string    // its name
	// elsewhere: the action's Do.Elsewhere; esc, the escape that
	// ElsewhereEscape runs first.
	elsewhere string
	esc       Actor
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

// SetWake has the log call f when it queues a send, so a machine asleep
// waiting for input looks again at once rather than at the end of its
// sleep; a send is typed only at a wait (Waiting). Without it a helper
// that answers each turn loses the rest of an idle sleep every time.
func (l *Log) SetWake(f func()) {
	if l == nil {
		return
	}
	l.mu.Lock()
	l.wake = f
	l.mu.Unlock()
}

// queue adds a send to the queue and wakes the machine to type it.
// Called with the lock held.
func (l *Log) queue(q queued) {
	l.sends = append(l.sends, q)
	if l.wake != nil {
		l.wake()
	}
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
		Type      string          `json:"type"`
		ID        string          `json:"id"`
		Keys      *string         `json:"keys"`
		WaitFor   json.RawMessage `json:"wait_for"`
		TimeoutMS int             `json:"timeout_ms"`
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
		kinds, err := promptList(c.WaitFor)
		if err != nil {
			l.reject(c.ID, err.Error(), line)
			return
		}
		l.Send(Send{Type: TypeSend, ID: c.ID, Keys: *c.Keys, WaitFor: kinds, TimeoutMS: c.TimeoutMS})
	case TypeDo:
		l.readDo(line)
	case TypeAbort:
		l.Abort()
	case "":
		l.reject(c.ID, "command without a type", line)
	default:
		l.reject(c.ID, fmt.Sprintf("unknown command type %q", c.Type), line)
	}
}

// promptList reads wait_for: one prompt kind or a list of them.
func promptList(raw json.RawMessage) ([]string, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var kinds []string
	var one string
	if err := json.Unmarshal(raw, &one); err == nil {
		kinds = []string{one}
	} else if err := json.Unmarshal(raw, &kinds); err != nil {
		return nil, errors.New("wait_for is not a prompt kind or a list of them")
	}
	return kinds, nil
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
	case s.TimeoutMS < 0:
		err = errors.New("timeout_ms is negative")
	}
	for _, k := range s.WaitFor {
		if err == nil && !slices.Contains(PromptKinds, k) {
			err = fmt.Errorf("wait_for has an unknown prompt kind %q", k)
		}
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
	q := queued{id: s.ID, keys: keys, waitFor: s.WaitFor}
	if s.TimeoutMS > 0 {
		q.deadline = l.now().Add(time.Duration(s.TimeoutMS) * time.Millisecond)
	}
	l.queue(q)
	return nil
}

// Abort drops every queued send, each with an error event. A send
// already typed is not undone: its reply turn still comes.
func (l *Log) Abort() {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.exited {
		return
	}
	for _, q := range l.sends {
		if q.act != nil {
			l.endQueued(q, ReasonAborted, "aborted")
			continue
		}
		l.emit(TypeError, &CmdError{ID: q.id, Error: "aborted"})
	}
	l.sends = nil
	l.stopActive(ReasonAborted, "aborted")
}

// expire fails queued sends whose timeout has passed. Called with the
// lock held, at each wait.
func (l *Log) expire() {
	now := l.now()
	kept := l.sends[:0]
	for _, q := range l.sends {
		if q.deadline.IsZero() || now.Before(q.deadline) {
			kept = append(kept, q)
			continue
		}
		msg := "timed out before the keys were typed"
		if len(q.waitFor) > 0 {
			msg = "timed out waiting for a " + strings.Join(q.waitFor, " or ") + " prompt"
		}
		if q.act != nil {
			l.endQueued(q, ReasonTimeout, msg)
			continue
		}
		l.emit(TypeError, &CmdError{ID: q.id, Error: msg})
	}
	clear(l.sends[len(kept):])
	l.sends = kept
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
// nothing is pending, so a helper's keys never land in the middle of
// output or of a line the player is typing, and the prompt is one the
// send waits for. Called with the lock held; the caller types the keys
// with the returned func after unlocking.
func (l *Log) nextSend() ([]byte, func([]byte)) {
	if len(l.sends) > 0 {
		l.expire()
	}
	if a := l.active; a != nil && !l.now().Before(a.deadline) {
		l.stopActive(ReasonTimeout, "timed out")
	}
	if l.input == nil || l.inFlight || l.exited || l.out.Len() > 0 || l.keys.Len() > 0 {
		return nil, nil
	}
	// A running action types its own keys; nothing else is typed until
	// it ends.
	if l.active != nil {
		if keys := l.activeKeys(); keys != nil {
			return keys, l.input
		}
		return nil, nil
	}
	if len(l.sends) == 0 {
		return nil, nil
	}
	// An action asked to fail away from its start prompts ends now, and
	// one asked to escape first gets there itself.
	for len(l.sends) > 0 {
		q := &l.sends[0]
		if q.act == nil || len(q.waitFor) == 0 || slices.Contains(q.waitFor, l.prompt) {
			break
		}
		switch q.elsewhere {
		case ElsewhereFail:
			l.endQueued(*q, ReasonWrongPrompt, l.wrongPrompt(q.waitFor))
			l.sends = l.sends[1:]
			continue
		case ElsewhereEscape:
			q.act = &escapeThen{esc: q.esc, act: q.act, prompt: l.prompt, line: l.promptLine, log: l}
			q.waitFor = nil
		}
		break
	}
	if len(l.sends) == 0 {
		return nil, nil
	}
	q := l.sends[0]
	// Nothing is pending, so the game waits at the last turn's prompt.
	// A send for another prompt stays queued, and so do those after it.
	if len(q.waitFor) > 0 && !slices.Contains(q.waitFor, l.prompt) {
		return nil, nil
	}
	l.sends = l.sends[1:]
	if q.act != nil {
		l.begin(q)
		if keys := l.activeKeys(); keys != nil {
			return keys, l.input
		}
		return nil, nil
	}
	l.inFlight, l.replyTo = true, q.id
	return q.keys, l.input
}
