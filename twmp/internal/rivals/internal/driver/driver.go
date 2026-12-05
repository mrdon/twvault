// Package driver turns a game's event stream (docs/events.md) into
// blocking calls: Do runs a named action and returns its done event,
// Send types keys and returns the turn they led to. A rival's brain runs
// on one goroutine and only waits here, so the order of events, never
// their timing, decides what it does.
//
// Every event read is handed to an observer on the calling goroutine,
// before the call that was waiting for it returns, so the rival's beliefs
// are up to date whenever it decides.
package driver

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"

	"github.com/mrdon/twvault/internal/events"
)

// ErrExited: the game exited; no more commands can be run.
var ErrExited = errors.New("the game exited")

// actionTimeout bounds one action. It is wall time, so it is generous:
// a busy host must never make an action time out in one run and not
// another. Rivals limit their day by turns and action counts instead.
const actionTimeout = 10 * 60 * 1000

// Observer sees every event, in order: its type and its JSON line.
type Observer func(typ string, line []byte)

// Driver plays through one session's event stream.
type Driver struct {
	lines   chan []byte
	send    func([]byte)
	observe Observer

	nextID  int
	started bool   // the stream's start event was read: commands can run
	prompt  string // the kind of the latest turn's prompt
	exited  bool
	Actions int // actions and sends run, for limits and reports
	Turns   int // turns read: each a wait for input
	// Seq is the latest turn's seq: the game waits at its prompt.
	Seq int64
}

// New makes a driver that reads the stream from r (on a goroutine of
// its own), writes commands with send (events.Log.Command, or a line to
// the input channel), and hands every event to observe.
func New(r io.Reader, send func(line []byte), observe Observer) *Driver {
	d := &Driver{lines: make(chan []byte, 1024), send: send, observe: observe}
	go func() {
		sc := bufio.NewScanner(r)
		sc.Buffer(nil, 4<<20)
		for sc.Scan() {
			d.lines <- append([]byte(nil), sc.Bytes()...)
		}
		close(d.lines)
	}()
	return d
}

// Prompt is the kind of prompt the game waited at last.
func (d *Driver) Prompt() string { return d.prompt }

// Exited reports whether the game has exited.
func (d *Driver) Exited() bool { return d.exited }

// head is the fields of any event the driver looks at.
type head struct {
	Type      string        `json:"type"`
	ID        string        `json:"id"`
	InReplyTo string        `json:"in_reply_to"`
	Seq       int64         `json:"seq"`
	Error     string        `json:"error"`
	Prompt    events.Prompt `json:"prompt"`
}

// pump reads events, observing each, until stop says so. It fails with
// ErrExited at the game's exit and with ctx's error when ctx ends.
func (d *Driver) pump(ctx context.Context, stop func(h *head, line []byte) (bool, error)) error {
	if d.exited {
		return ErrExited
	}
	for {
		var line []byte
		var ok bool
		select {
		case line, ok = <-d.lines:
		case <-ctx.Done():
			return ctx.Err()
		}
		if !ok {
			d.exited = true
			return ErrExited
		}
		var h head
		if err := json.Unmarshal(line, &h); err != nil {
			return fmt.Errorf("bad event %q: %w", line, err)
		}
		if d.observe != nil {
			d.observe(h.Type, line)
		}
		switch h.Type {
		case events.TypeStart:
			d.started = true
		case events.TypeTurn:
			d.prompt = h.Prompt.Kind
			d.Turns++
			d.Seq = h.Seq
		case events.TypeExit:
			d.exited = true
			return ErrExited
		}
		done, err := stop(&h, line)
		if done || err != nil {
			return err
		}
	}
}

// ready waits for the stream's start: a command sent before the game
// has started its event log is rejected.
func (d *Driver) ready(ctx context.Context) error {
	if d.started {
		return nil
	}
	return d.pump(ctx, func(*head, []byte) (bool, error) { return d.started, nil })
}

func (d *Driver) id() string {
	d.nextID++
	return fmt.Sprintf("r%d", d.nextID)
}

// Do runs a named action and returns its done event. args are the
// action's arguments (docs/events.md). If the game waits elsewhere, the
// action escapes to the command prompt first. A command the game
// rejects is an error; an action that ran but failed is a done with
// OK false, not an error.
func (d *Driver) Do(ctx context.Context, action string, args map[string]any) (*events.Done, error) {
	if err := d.ready(ctx); err != nil {
		return nil, err
	}
	id := d.id()
	cmd := map[string]any{}
	maps.Copy(cmd, args)
	cmd["type"], cmd["id"], cmd["action"] = events.TypeDo, id, action
	cmd["timeout_ms"], cmd["elsewhere"] = actionTimeout, events.ElsewhereEscape
	line, err := json.Marshal(cmd)
	if err != nil {
		return nil, err
	}
	d.Actions++
	d.send(line)
	var done *events.Done
	err = d.pump(ctx, func(h *head, line []byte) (bool, error) {
		switch {
		case h.Type == events.TypeError && h.ID == id:
			return true, fmt.Errorf("%s rejected: %s", action, h.Error)
		case h.Type == events.TypeDone && h.ID == id:
			done = &events.Done{}
			return true, json.Unmarshal(line, done)
		}
		return false, nil
	})
	return done, err
}

// Send types keys when the game waits at a prompt of one of the kinds
// in waitFor (any, if none) and returns the turn they led to, once its
// events are all in.
func (d *Driver) Send(ctx context.Context, keys string, waitFor ...string) (*events.Turn, error) {
	if err := d.ready(ctx); err != nil {
		return nil, err
	}
	id := d.id()
	line, err := json.Marshal(events.Send{Type: events.TypeSend, ID: id, Keys: keys,
		WaitFor: waitFor, TimeoutMS: actionTimeout})
	if err != nil {
		return nil, err
	}
	d.Actions++
	d.send(line)
	var turn *events.Turn
	err = d.pump(ctx, func(h *head, line []byte) (bool, error) {
		switch {
		case h.Type == events.TypeError && h.ID == id:
			return true, fmt.Errorf("send %q rejected: %s", keys, h.Error)
		case h.Type == events.TypeTurn && h.InReplyTo == id:
			turn = &events.Turn{}
			return false, json.Unmarshal(line, turn)
		case h.Type == events.TypeTurnEnd && turn != nil && h.Seq == turn.Seq:
			return true, nil
		}
		return false, nil
	})
	return turn, err
}

// Wait reads events until the game exits, as after quitting.
func (d *Driver) Wait(ctx context.Context) error {
	err := d.pump(ctx, func(*head, []byte) (bool, error) { return false, nil })
	if errors.Is(err, ErrExited) {
		return nil
	}
	return err
}

// Drain discards the rest of the stream in the background, once the
// rival is done with it, so the game never blocks writing to it.
func (d *Driver) Drain() {
	go func() {
		for range d.lines {
		}
	}()
}
