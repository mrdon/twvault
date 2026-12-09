package assist

import (
	"errors"
	"fmt"
	"strings"
	"sync"

	"go.starlark.net/starlark"

	"github.com/mrdon/twvault/internal/events"
)

// A script runs on its own goroutine, but everything it learns or does
// goes through the helper's: each builtin sends a request and blocks
// for the answer. Queries are answered there at once; an action
// becomes the errand's next step and is answered with its done; a
// library call (explore, goto, pair) runs the built-in errand as a
// sub-errand and is answered with how it ended. So the helper keeps its
// no-locks model, and the script's actions are the errand's steps,
// with every check a step gets.

// scriptErrand is a script run as an errand.
type scriptErrand struct {
	running
	sc      *Script
	answers *starlark.Dict
	req     chan scriptReq
	resp    chan scriptResp
	quit    chan struct{} // closed when the errand is over, however it ended
	once    sync.Once
	started bool
	pend    *pending // the action under way
	sub     errand   // the library errand under way
	status  string   // what the script last said of itself
	acts    int
}

// scriptReq is a script's request of the helper: exactly one is set.
type scriptReq struct {
	query  func(h *helper) (starlark.Value, error)
	act    func(h *helper) (*pending, error)
	sub    func(h *helper) (errand, end, error)
	status *string
	end    *end
}

type scriptResp struct {
	v   starlark.Value
	err error
}

// pending is an action a script asked for, until its done. A move goes
// a warp at a time along the helper's route (towards), plotting first
// when it knows none; the script gets the done of the warp.
type pending struct {
	s       step
	move    bool
	to      int
	plotted bool
}

var (
	errStopped = errors.New("stopped")
	errQuit    = errors.New("the errand ended")
)

// stopNote is how stop(note) ends a script: done, with its note.
type stopNote struct{ note string }

func (s stopNote) Error() string { return "stop: " + s.note }

const runKey = "assist.script"

func newScriptErrand(sc *Script, answers *starlark.Dict) *scriptErrand {
	return &scriptErrand{sc: sc, answers: answers, req: make(chan scriptReq),
		resp: make(chan scriptResp), quit: make(chan struct{})}
}

func (e *scriptErrand) label() string {
	if e.sub != nil {
		return e.sc.Name + ": " + e.sub.label()
	}
	return e.sc.Name
}

func (e *scriptErrand) progress() string {
	if e.sub != nil {
		return e.sub.progress()
	}
	return e.status
}

func (e *scriptErrand) summary() string {
	if e.acts == 0 {
		return ""
	}
	return " " + plural(e.acts, "action") + "."
}

func (e *scriptErrand) sent(id string) {
	e.running.sent(id)
	if e.sub != nil {
		e.sub.sent(id)
	}
}

func (e *scriptErrand) stop() {
	e.running.stop()
	if e.sub != nil {
		e.sub.stop()
	}
}

func (e *scriptErrand) earned(exp int) {
	e.running.earned(exp)
	if e.sub != nil {
		e.sub.earned(exp)
	}
}

// close ends the script's goroutine wherever it is: the helper ended
// the errand (the game exited, the reserve, harm) or the call ended.
func (e *scriptErrand) close() { e.once.Do(func() { close(e.quit) }) }

// inner is the errand doing the work: a script's library errand, else
// the errand itself. Code that asks what kind of errand runs asks it.
func inner(e errand) errand {
	if s, ok := e.(*scriptErrand); ok && s.sub != nil {
		return s.sub
	}
	return e
}

func (e *scriptErrand) next(h *helper, d *events.Done) (step, end) {
	switch {
	case e.sub != nil:
		s, en := e.sub.next(h, d)
		if en.note == "" && s.action != "" {
			if h.steps >= maxScriptActions {
				return step{}, fail(fmt.Sprintf("Stopped: %s sent %d actions, the most a run may.", e.sc.Name, maxScriptActions))
			}
			return s, end{}
		}
		e.sub = nil
		e.reply(subResult(en), nil)
	case e.pend != nil:
		if s, ok := e.advance(h, d); ok {
			return s, end{}
		}
	case !e.started:
		e.started = true
		go e.run()
	}
	return e.serve(h)
}

// advance carries the action under way on with d (nil: asked again,
// after the helper's own scan before a warp): its next step, or false
// once the script has been answered.
func (e *scriptErrand) advance(h *helper, d *events.Done) (step, bool) {
	p := e.pend
	if d != nil && !(p.move && d.Action == "plot" && d.OK) {
		e.pend = nil
		e.reply(doneValue(d), nil)
		return step{}, false
	}
	if !p.move {
		if h.bestRefused && p.s.args["haggle"] == "best" {
			p.s.args["haggle"] = "auto"
		}
		return p.s, true
	}
	if h.w.Here == p.to {
		e.pend = nil
		e.reply(moveResult(h.w.Here, ""), nil)
		return step{}, false
	}
	s, en := h.towards(p.to, &p.plotted)
	if en.note != "" {
		e.pend = nil
		e.reply(moveResult(h.w.Here, en.note), nil)
		return step{}, false
	}
	return s, true
}

// serve answers the script until it asks for an action (the step to
// send) or ends.
func (e *scriptErrand) serve(h *helper) (step, end) {
	for {
		var r scriptReq
		select {
		case r = <-e.req:
		case <-e.quit:
			return step{}, fail("Stopped.")
		}
		switch {
		case r.end != nil:
			return step{}, *r.end
		case r.status != nil:
			e.status = *r.status
			h.publish()
			e.reply(starlark.None, nil)
		case e.stopped:
			e.reply(nil, errStopped)
		case r.query != nil:
			e.reply(r.query(h))
		case h.steps >= maxScriptActions:
			e.reply(nil, fmt.Errorf("the most actions a run may send is %d", maxScriptActions))
		case r.act != nil:
			p, err := r.act(h)
			if err != nil {
				e.reply(nil, err)
				continue
			}
			e.acts++
			e.pend = p
			if s, ok := e.advance(h, nil); ok {
				return s, end{}
			}
		case r.sub != nil:
			sub, refused, err := r.sub(h)
			if err != nil || refused.note != "" {
				e.reply(subResult(refused), err)
				continue
			}
			sub.setReserve(e.keep)
			e.acts++
			s, en := sub.next(h, nil)
			if en.note != "" || s.action == "" {
				e.reply(subResult(en), nil)
				continue
			}
			e.sub = sub
			return s, end{}
		}
	}
}

func (e *scriptErrand) reply(v starlark.Value, err error) {
	select {
	case e.resp <- scriptResp{v, err}:
	case <-e.quit:
	}
}

// call is a builtin's request, from the script's goroutine.
func (e *scriptErrand) call(r scriptReq) (starlark.Value, error) {
	select {
	case e.req <- r:
	case <-e.quit:
		return nil, errQuit
	}
	select {
	case a := <-e.resp:
		return a.v, a.err
	case <-e.quit:
		return nil, errQuit
	}
}

// run is the script's goroutine: main(answers), then how it ended.
func (e *scriptErrand) run() {
	th := &starlark.Thread{Name: e.sc.Name, Print: func(_ *starlark.Thread, msg string) {
		e.call(scriptReq{status: &msg})
	}}
	th.SetLocal(runKey, e)
	th.SetMaxExecutionSteps(maxScriptSteps)
	go func() {
		// Esc can't reach a script that is only computing (the helper
		// waits on it), but the call ending can.
		<-e.quit
		th.Cancel("the errand ended")
	}()
	en := e.exec(th)
	select {
	case e.req <- scriptReq{end: &en}:
	case <-e.quit:
	}
}

func (e *scriptErrand) exec(th *starlark.Thread) end {
	g, err := starlark.ExecFileOptions(fileOptions, th, "script.star", e.sc.Source, builtins())
	var v starlark.Value
	if err == nil {
		v, err = starlark.Call(th, g["main"], starlark.Tuple{e.answers}, nil)
	}
	var sn stopNote
	switch {
	case err == nil:
		if s, ok := starlark.AsString(v); ok && s != "" {
			return done(s)
		}
		return done(e.sc.Name + ": done." + e.summary())
	case errors.As(err, &sn):
		return done(sn.note + e.summary())
	case errors.Is(err, errStopped) || e.stopped:
		return stopped("Stopped " + e.sc.Name + "." + e.summary())
	case errors.Is(err, errQuit):
		return fail("Stopped.")
	case strings.Contains(err.Error(), "too many steps"):
		return fail(fmt.Sprintf("Stopped: %s ran too long.", e.sc.Name) + e.summary())
	}
	return fail(fmt.Sprintf("%s: %s", e.sc.Name, scriptError(err)) + e.summary())
}

// subResult is what a library call returns: how its errand ended.
func subResult(en end) starlark.Value {
	return record(map[string]starlark.Value{
		"ok": starlark.Bool(en.kind == NoteDone || en.kind == ""), "kind": starlark.String(en.kind),
		"note": starlark.String(en.note)})
}

// moveResult is a move's result the helper settled without the game: here
// already, or no route around the hazards (why).
func moveResult(here int, why string) starlark.Value {
	r := map[string]starlark.Value{"ok": starlark.Bool(why == ""), "action": starlark.String("move"),
		"sector": starlark.MakeInt(here), "reason": starlark.String(""), "error": starlark.String(why)}
	if why != "" {
		r["reason"] = starlark.String(events.ReasonNoRoute)
	}
	return record(r)
}

// doneValue is an action's done, for the script.
func doneValue(d *events.Done) starlark.Value {
	r := map[string]starlark.Value{"ok": starlark.Bool(d.OK), "action": starlark.String(d.Action),
		"reason": starlark.String(d.Reason), "error": starlark.String(d.Error),
		"sector": optInt(d.Sector), "planet": optInt(d.Planet), "path": ints(d.Path)}
	var trades, moves []starlark.Value
	for _, t := range d.Trades {
		trades = append(trades, record(map[string]starlark.Value{"product": starlark.String(t.Product),
			"side": starlark.String(t.Side), "quantity": starlark.MakeInt(t.Quantity),
			"price": starlark.MakeInt64(t.Price)}))
	}
	for _, m := range d.Moved {
		moves = append(moves, record(map[string]starlark.Value{"product": starlark.String(m.Product),
			"side": starlark.String(m.Side), "count": starlark.MakeInt(m.Count), "group": starlark.String(m.Group)}))
	}
	r["trades"], r["moved"] = starlark.NewList(trades), starlark.NewList(moves)
	return record(r)
}
