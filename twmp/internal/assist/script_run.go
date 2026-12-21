package assist

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/canonical/starlark/starlark"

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
	panics  *panicLog // the helper's, set when it starts
	req     chan scriptReq
	resp    chan scriptResp
	quit    chan struct{} // closed when the errand is over, however it ended
	once    sync.Once
	started bool
	th      *starlark.Thread
	pend    *pending // the action under way
	sub     errand   // the library errand under way
	last    errand   // the library errand that ran last
	over    *end     // how the script ended, once it has
	status  string   // what the script last said of itself
	acts    int
	log     runLog // what it did, for the script writer (runlog.go)
	subCall string // the library call under way, as written
	turnsAt int    // the turns left when it started, for stop_on's turns
	moved   bool   // a warp was made, by the script or its library errand
	goes    bool   // its work is to go somewhere: refused before a warp, no Again
	// A bundled script run for a menu item (bundled.go): what it is
	// called while it runs, and the errand the menu built for its
	// library call named preparedFor.
	name        string
	prepared    errand
	preparedFor string
	// made is what the run did that lasts past it: "Made planet X in
	// sector 21." Every ending note says it, so a run that stops later
	// still tells the player (Bridge, 2026-12-21: a planet made, then a
	// failed move's note hid it).
	made []string
	// dry is a dry run's builtins (dryrun.go); nil: the real ones.
	dry starlark.StringDict
}

// scriptReq is a script's request of the helper: exactly one is set.
type scriptReq struct {
	query  func(h *helper) (starlark.Value, error)
	act    func(h *helper) (*pending, error)
	sub    func(h *helper) (errand, end, error)
	call   string // sub's call, as written: pair(3, 2)
	status *string
	end    *end
}

type scriptResp struct {
	v   starlark.Value
	err error
}

// pending is an action a script asked for, until its done. A move flies
// the game's course a warp at a time (towards), plotted first; the
// script gets the done of the warp.
type pending struct {
	s       step
	move    bool
	to      int
	plotted bool
	through func(int) bool // a move's through_suspects, nil for none
	// then, if set, is sent once s succeeds (info, to see the gear);
	// the script gets s's done, main, kept meanwhile.
	then step
	main *events.Done
	// mark is where the notices stood when s went (script_fight.go).
	mark fightMark
	// settled, if set, is the answer with nothing to send (to_command()
	// at the command prompt already).
	settled starlark.Value
}

// call is the action as the run log names it: move(571), trade.
func (p *pending) call() string {
	if p.move {
		return fmt.Sprintf("move(%d)", p.to)
	}
	return p.s.action
}

var (
	errStopped = errors.New("stopped")
	errQuit    = errors.New("the errand ended")
)

// stopNote is how stop(note, kind) ends a script: with its note, done
// unless it says stopped or failed.
type stopNote struct{ note, kind string }

func (s stopNote) Error() string { return "stop: " + s.note }

const runKey = "assist.script"

func newScriptErrand(sc *Script, answers *starlark.Dict) *scriptErrand {
	return &scriptErrand{sc: sc, answers: answers, req: make(chan scriptReq),
		resp: make(chan scriptResp), quit: make(chan struct{})}
}

func (e *scriptErrand) label() string {
	switch {
	case e.sub != nil && e.sc.Builtin:
		return e.sub.label()
	case e.sub != nil:
		return e.sc.Name + ": " + e.sub.label()
	case e.name != "":
		return e.name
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
	if e.sc.Builtin {
		// A menu item's: what its errand did, as the errand says it.
		if s := cmpErrand(e.sub, e.last); s != nil {
			return s.summary()
		}
		return ""
	}
	if e.acts == 0 {
		return ""
	}
	return e.madeNote("") + " " + plural(e.acts, "action") + "."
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

// cmpErrand is the first errand that isn't nil.
func cmpErrand(es ...errand) errand {
	for _, e := range es {
		if e != nil {
			return e
		}
	}
	return nil
}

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
	case e.over != nil:
		return step{}, *e.over // asked again after the end: it stays over
	case e.sub != nil:
		s, en := e.sub.next(h, d)
		if hs, ok := h.holoFirst(en); ok {
			// The errand is stuck at a suspect a holo scan can settle:
			// scan, and the errand goes on, as when it runs alone.
			h.scanning = "holo"
			return hs, end{}
		}
		if en.note == "" && s.action != "" {
			if h.steps >= maxScriptActions && !e.sc.Builtin {
				return step{}, fail(fmt.Sprintf("Stopped: %s sent %d actions, the most a run may.", e.sc.Name, maxScriptActions))
			}
			return s, end{}
		}
		if g, ok := e.sub.(*goTo); ok && g.moved {
			e.moved = true
		}
		e.sub, e.last = nil, e.sub
		e.logEnd(e.subCall, en, h.w.Here)
		e.reply(subResult(en), nil)
	case e.pend != nil:
		if s, ok := e.advance(h, d); ok {
			return s, end{}
		}
	case !e.started:
		e.started = true
		e.turnsAt = h.w.Turns()
		e.log.turns = h.w.Turns()
		e.th = e.thread()
		e.panics = h.panics
		go e.run()
	}
	return e.serve(h)
}

// advance carries the action under way on with d (nil: asked again,
// after the helper's own scan before a warp): its next step, or false
// once the script has been answered.
func (e *scriptErrand) advance(h *helper, d *events.Done) (step, bool) {
	p := e.pend
	if d != nil && d.OK && d.Action == "scan" && p.s.args["kind"] == "density" {
		// The script's own look ahead: the warp it makes next needn't
		// have the helper scan again (look).
		h.scannedAt, h.hasScanner = h.w.Here, true
	}
	if d != nil && d.OK && d.Action == "move" {
		e.moved = true
	}
	if d != nil && p.move && d.Action == "plot" && !d.OK {
		// No course for the move: why, in the helper's words.
		e.pend = nil
		why := fmt.Sprintf("No course to %d: %s.", p.to, words(d))
		e.log.step(RunStep{Call: p.call(), Reason: events.ReasonNoRoute, Note: why, Sector: h.w.Here})
		e.reply(moveResult(h.w.Here, why, events.ReasonNoRoute), nil)
		return step{}, false
	}
	if d != nil && !(p.move && d.Action == "plot" && d.OK) {
		if p.main == nil && d.OK && p.then.action != "" {
			p.main = d
			return p.then, true
		}
		if p.main != nil {
			d = p.main // then's done only refreshed what the helper knows
		}
		e.pend = nil
		e.lasting(p.s, d, h.w.Here)
		e.logDone(p.call(), d)
		e.reply(h.doneValue(d, fightFields(h, p.mark)), nil)
		return step{}, false
	}
	if !p.move {
		if mode, _ := p.s.args["haggle"].(string); h.bestRefused && refusable(mode) {
			p.s.args["haggle"] = "auto"
		}
		if !p.mark.set {
			p.mark = h.markFight()
		}
		return p.s, true
	}
	if !p.plotted && h.prompt != events.PromptCommand {
		// The computer plots only from the command prompt: a script
		// started elsewhere gets there first (to_command()).
		e.pend = nil
		why := wrongPrompt("move", h.prompt)
		e.log.step(RunStep{Call: p.call(), Reason: events.ReasonWrongPrompt, Note: why, Sector: h.w.Here})
		e.reply(moveResult(h.w.Here, why, events.ReasonWrongPrompt), nil)
		return step{}, false
	}
	if h.w.Here == p.to {
		e.pend = nil
		e.log.step(RunStep{Call: p.call(), OK: true, Sector: h.w.Here})
		e.reply(moveResult(h.w.Here, "", ""), nil)
		return step{}, false
	}
	s, en := h.towardsThrough(p.to, &p.plotted, p.through)
	if en.note != "" {
		e.pend = nil
		why := cmp.Or(en.reason, events.ReasonNoRoute)
		e.log.step(RunStep{Call: p.call(), Reason: why, Note: en.note, Sector: h.w.Here})
		e.reply(moveResult(h.w.Here, en.note, why), nil)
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
		case <-time.After(maxScriptCompute):
			// The helper waits on a script that is only computing: the
			// step budget bounds that, and this backstops it.
			e.th.Cancel("too many steps")
			continue
		}
		switch {
		case r.end != nil:
			e.over = r.end
			return step{}, *r.end
		case r.status != nil:
			e.status = *r.status
			e.log.say(e.status)
			h.publish()
			e.reply(starlark.None, nil)
		case e.stopped:
			e.reply(nil, errStopped)
		case r.query != nil:
			e.reply(r.query(h))
		case h.steps >= maxScriptActions && !e.sc.Builtin:
			e.reply(nil, fmt.Errorf("the most actions a run may send is %d", maxScriptActions))
		case r.act != nil:
			p, err := r.act(h)
			if err != nil {
				e.logErr("action", err)
				e.reply(nil, err)
				continue
			}
			if p.settled != nil {
				e.reply(p.settled, nil)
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
				if err != nil {
					e.logErr(r.call, err)
				} else {
					e.logEnd(r.call, refused, h.w.Here)
				}
				e.reply(subResult(refused), err)
				continue
			}
			sub.setReserve(e.keep)
			e.acts++
			s, en := sub.next(h, nil)
			if en.note != "" || s.action == "" {
				e.logEnd(r.call, en, h.w.Here)
				e.reply(subResult(en), nil)
				continue
			}
			e.sub, e.subCall = sub, r.call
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
	th := e.th
	go func() {
		// Esc can't reach a script that is only computing (the helper
		// waits on it), but the call ending can.
		<-e.quit
		th.Cancel("the errand ended")
	}()
	en := e.safeExec(th)
	select {
	case e.req <- scriptReq{end: &en}:
	case <-e.quit:
	}
}

func (e *scriptErrand) thread() *starlark.Thread {
	th := &starlark.Thread{Name: e.sc.Name, Print: func(_ *starlark.Thread, msg string) {
		e.call(scriptReq{status: &msg})
	}}
	th.SetLocal(runKey, e)
	limit(th)
	return th
}

// limit bounds a run: its steps and the memory it allocates (counted in
// bytes, values the builtins return included), and every function it
// calls must declare itself safe, so a script can't build a value big
// enough to take the server down.
func limit(th *starlark.Thread) {
	th.SetMaxSteps(maxScriptSteps)
	th.SetMaxAllocs(maxScriptAllocs)
	th.RequireSafety(scriptSafety)
}

// safeExec is exec ending the script, not the server, on a panic in a
// builtin (rescue.go).
func (e *scriptErrand) safeExec(th *starlark.Thread) (en end) {
	defer func() {
		if e.panics.recovered("script "+e.sc.Name, recover()) {
			en = fail("Stopped: " + e.sc.Name + " hit a bug in the helper." + e.summary())
		}
	}()
	return e.exec(th)
}

func (e *scriptErrand) exec(th *starlark.Thread) end {
	predeclared := e.dry
	if predeclared == nil {
		predeclared = builtins()
	}
	g, err := e.sc.prog.Init(th, predeclared)
	var v starlark.Value
	if err == nil {
		v, err = starlark.Call(th, g["main"], starlark.Tuple{e.answers}, nil)
	}
	var sn stopNote
	switch {
	case err == nil:
		if s, ok := starlark.AsString(v); ok && s != "" {
			return done(s + e.madeNote(s))
		}
		if en, ok := endOf(v); ok {
			return en // a library call's result, returned: how it ended
		}
		return done(e.sc.Name + ": done." + e.summary())
	case errors.As(err, &sn):
		return end{note: sn.note + e.summary(), kind: sn.kind}
	case errors.Is(err, errStopped) || e.stopped:
		return stopped("Stopped " + e.sc.Name + "." + e.summary())
	case errors.Is(err, errQuit):
		return fail("Stopped.")
	case errors.As(err, new(*starlark.StepsSafetyError)) || strings.Contains(err.Error(), "too many steps"):
		return fail(fmt.Sprintf("Stopped: %s ran too long.", e.sc.Name) + e.summary())
	case errors.As(err, new(*starlark.AllocsSafetyError)):
		return fail(fmt.Sprintf("Stopped: %s used too much memory.", e.sc.Name) + e.summary())
	}
	return fail(fmt.Sprintf("%s: %s", e.sc.Name, scriptError(err)) + e.summary())
}

// endOf reads a library call's result back into how it ended.
func endOf(v starlark.Value) (end, bool) {
	r, ok := v.(interface {
		Attr(string) (starlark.Value, error)
	})
	if !ok {
		return end{}, false
	}
	k, _ := r.Attr("kind")
	n, _ := r.Attr("note")
	why, _ := r.Attr("reason")
	reason, _ := starlark.AsString(why)
	kind, ok1 := starlark.AsString(k)
	note, ok2 := starlark.AsString(n)
	if !ok1 || !ok2 || note == "" || !slices.Contains([]string{NoteDone, NoteStopped, NoteFailed}, kind) {
		return end{}, false
	}
	return end{note: note, kind: kind, reason: reason}, true
}

// subResult is what a library call returns: how its errand ended.
func subResult(en end) starlark.Value {
	return record(map[string]starlark.Value{
		"ok": starlark.Bool(en.kind == NoteDone || en.kind == ""), "kind": starlark.String(en.kind),
		"note": starlark.String(en.note), "reason": starlark.String(en.reason)})
}

// moveResult is a move's result the helper settled without the game:
// here already, or why not (reason no_route: no course; hazard: the
// course runs through a sector the helper keeps out of).
func moveResult(here int, why, reason string) starlark.Value {
	return record(map[string]starlark.Value{"ok": starlark.Bool(why == ""), "action": starlark.String("move"),
		"sector": starlark.MakeInt(here), "reason": starlark.String(reason), "error": starlark.String(why)})
}

// doneValue is an action's done, for the script, with more fields.
// Its error is the
// helper's words, never the game's text. A plot whose course runs
// through a sector the helper keeps out of (not a suspect: Smart move
// flies up to one) is not ok, reason hazard, its path still given.
func (h *helper) doneValue(d *events.Done, more map[string]starlark.Value) starlark.Value {
	ok, reason, why := d.OK, d.Reason, ""
	if !ok {
		why = words(d)
	}
	if reason == events.ReasonWrongPrompt {
		why = wrongPrompt(d.Action, h.prompt) // the decoder's words quote the game's line
	}
	if ok && d.Action == "plot" && len(d.Path) > 1 {
		if s := h.hardHazard(d.Path[1:]); s != 0 {
			ok, reason, why = false, ReasonHazard, h.notGoing(d.Path[len(d.Path)-1], s)
		}
	}
	r := map[string]starlark.Value{"ok": starlark.Bool(ok), "action": starlark.String(d.Action),
		"reason": starlark.String(reason), "error": starlark.String(why),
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
	var bought []starlark.Value
	for _, b := range d.Bought {
		price := starlark.Value(starlark.None)
		if b.Price != nil {
			price = starlark.MakeInt64(*b.Price)
		}
		bought = append(bought, record(map[string]starlark.Value{"item": starlark.String(b.Item),
			"count": starlark.MakeInt(b.Count), "price": price}))
	}
	r["bought"] = starlark.NewList(bought)
	// The StarDock's bounties: how far alignment moved; the
	// Underground's password, when told.
	r["alignment"], r["password"] = optInt(d.Alignment), starlark.String(d.Password)
	r["trades"], r["moved"] = starlark.NewList(trades), starlark.NewList(moves)
	for k, v := range more {
		r[k] = v
	}
	return record(r)
}
