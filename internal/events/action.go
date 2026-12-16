package events

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
)

// Named actions (do commands, see docs/events.md): the input channel
// names an action, and a version's Actions turns it into keys, one
// prompt's answer at a time, reading the turns and L2 events that come
// back, until it ends with a done event.

// DefaultDoTimeout bounds an action whose do command gave no timeout_ms.
const DefaultDoTimeout = 120 * time.Second

// maxSteps stops an action that keeps answering prompts without end
// (a loop between it and the game).
const maxSteps = 500

// Actor runs one action. It is only called with the log's lock held.
type Actor interface {
	// Start lists the prompt kinds the action can begin at. It is
	// queued until the game waits at one of them.
	Start() []string
	// Step is called once when the action begins (t is nil: the game
	// waits at the prompt of the last turn), then after each turn while
	// it runs, with the turn's L2 events. It says what to type next, or
	// that the action is over.
	Step(t *Turn, evs []Semantic) Step
}

// Step is what an Actor wants next.
type Step struct {
	// Keys are typed once the game waits with nothing pending. Empty,
	// with Done nil, waits for the next turn without typing.
	Keys string
	// Done ends the action. The log fills in its ID, Action and Seq.
	Done *Done
	// Events are L2 events the action reports itself, from what the
	// session already knows rather than from a turn (warp_map), written
	// as it steps, before any done. The log fills in their Seq.
	Events []Semantic
}

// Actions makes a version's actors. One is made per session, so it can
// remember what turns showed (the sector the ship is in, prices paid).
type Actions interface {
	// Turn sees every turn and its L2 events, before a running
	// action's Step.
	Turn(t *Turn, evs []Semantic)
	// New makes the actor for a do command; line is the whole command,
	// for the action's arguments. An error rejects the command.
	New(action string, line []byte) (Actor, error)
}

// ActionsFactory makes the Actions for a session.
type ActionsFactory func(Session) Actions

var (
	actMu       sync.Mutex
	actRegistry = map[string]ActionsFactory{}
)

// RegisterActions makes f the named actions of the given version IDs.
func RegisterActions(f ActionsFactory, versions ...string) {
	actMu.Lock()
	defer actMu.Unlock()
	for _, v := range versions {
		actRegistry[strings.ToLower(v)] = f
	}
}

// actionsFor returns the session's Actions, or nil when its version
// has none.
func actionsFor(s Session) Actions {
	actMu.Lock()
	f := actRegistry[registeredAs(s.Version, actRegistry)]
	actMu.Unlock()
	if f == nil {
		return nil
	}
	return f(s)
}

// running is the action under way.
type running struct {
	queued
	keys  []byte // typed at the next wait with nothing pending
	steps int
}

// Do queues a named action (see docs/events.md); line is the command as
// read, with the action's arguments. A rejected command gets an error
// event, and the error is returned too.
func (l *Log) Do(d Do, line []byte) error {
	if l == nil {
		return fmt.Errorf("no event log")
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.exited {
		return fmt.Errorf("the game has exited")
	}
	var act Actor
	var err error
	switch {
	case d.Action == "":
		err = fmt.Errorf("do without an action")
	case d.TimeoutMS < 0:
		err = fmt.Errorf("timeout_ms is negative")
	case d.Elsewhere != "" && d.Elsewhere != ElsewhereWait && d.Elsewhere != ElsewhereFail && d.Elsewhere != ElsewhereEscape:
		err = fmt.Errorf("elsewhere: want wait, fail or escape, not %q", d.Elsewhere)
	case l.acts == nil:
		err = fmt.Errorf("this game version has no named actions")
	case len(l.sends) >= MaxSends:
		err = fmt.Errorf("%d commands are already queued", MaxSends)
	default:
		act, err = l.acts.New(d.Action, line)
	}
	if err != nil {
		l.emit(TypeError, &CmdError{ID: d.ID, Error: err.Error()})
		return err
	}
	timeout := DefaultDoTimeout
	if d.TimeoutMS > 0 {
		timeout = time.Duration(d.TimeoutMS) * time.Millisecond
	}
	q := queued{id: d.ID, act: act, action: d.Action, waitFor: act.Start(),
		deadline: l.now().Add(timeout), elsewhere: d.Elsewhere}
	if d.Elsewhere == ElsewhereEscape {
		q.esc, err = l.acts.New("escape", []byte(`{}`))
		if err != nil {
			err = fmt.Errorf("elsewhere escape: %v", err)
			l.emit(TypeError, &CmdError{ID: d.ID, Error: err.Error()})
			return err
		}
	}
	l.queue(q)
	return nil
}

// wrongPrompt says where the game waits, for an action that starts
// elsewhere.
func (l *Log) wrongPrompt(start []string) string {
	return fmt.Sprintf("the game waits at a %s prompt (%q); the action starts at %s",
		l.prompt, strings.TrimSpace(l.promptLine), strings.Join(start, " or "))
}

// escapeThen runs the version's escape action to the command prompt,
// then the action: Do.Elsewhere "escape".
type escapeThen struct {
	esc, act     Actor
	escaped      bool
	prompt, line string // where the game waited when it began
	log          *Log
}

func (e *escapeThen) Start() []string { return nil }

func (e *escapeThen) Step(t *Turn, evs []Semantic) Step {
	if e.escaped {
		return e.act.Step(t, evs)
	}
	s := e.esc.Step(t, evs)
	if s.Done == nil {
		return s
	}
	if !s.Done.OK {
		s.Done.Error = "escape: " + s.Done.Error
		return s
	}
	e.escaped = true
	if t != nil {
		e.prompt, e.line = t.Prompt.Kind, t.Prompt.Line
	}
	if !slices.Contains(e.act.Start(), e.prompt) {
		e.log.promptLine = e.line
		return Step{Done: &Done{Reason: ReasonWrongPrompt, Error: e.log.wrongPrompt(e.act.Start())}}
	}
	return e.act.Step(nil, nil)
}

// begin starts the queued action q. Called with the lock held, when the
// game waits at a prompt q starts at, with nothing pending.
func (l *Log) begin(q queued) {
	l.active = &running{queued: q}
	l.step(nil, nil)
}

// step passes t (nil when the action begins) to the running action and
// takes what it wants next.
func (l *Log) step(t *Turn, evs []Semantic) {
	a := l.active
	a.steps++
	s := a.act.Step(t, evs)
	for _, e := range s.Events {
		e.l2().Seq = l.seq
		l.write(typeOf(e), e)
	}
	if s.Done == nil && a.steps > maxSteps {
		s.Done = &Done{Reason: ReasonUnexpected, Error: "the action took too many steps"}
	}
	switch {
	case s.Done != nil:
		l.finish(s.Done)
	case s.Keys != "":
		a.keys = []byte(s.Keys)
	}
}

// finish writes the running action's done event and ends it.
func (l *Log) finish(d *Done) {
	a := l.active
	l.active = nil
	d.ID, d.Action, d.Seq = a.id, a.action, l.seq
	l.emit(TypeDone, d)
}

// stopActive ends the running action, if any, with reason.
func (l *Log) stopActive(reason, msg string) {
	if l.active != nil {
		l.finish(&Done{Reason: reason, Error: msg})
	}
}

// endQueued writes the done event of an action that never started.
func (l *Log) endQueued(q queued, reason, msg string) {
	l.emit(TypeDone, &Done{ID: q.id, Action: q.action, Seq: l.seq, Reason: reason, Error: msg})
}

// activeKeys takes the running action's next keys to type now, nothing
// being pending, and marks them in flight. Nil if it has none.
func (l *Log) activeKeys() []byte {
	a := l.active
	if a == nil || a.keys == nil {
		return nil
	}
	keys := a.keys
	a.keys = nil
	l.inFlight, l.replyTo = true, a.id
	return keys
}

// readDo reads a do command line.
func (l *Log) readDo(line []byte) {
	var d Do
	if err := json.Unmarshal(line, &d); err != nil {
		l.reject("", "not a do command: "+err.Error(), line)
		return
	}
	l.Do(d, line)
}
