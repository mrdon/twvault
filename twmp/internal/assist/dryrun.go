package assist

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/canonical/starlark/starlark"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/world"
)

// The dry run (twmp/docs/bridge.md, "The dry run"): a script run
// against the world as the player's notebook predicts it, to show what
// it will do before the player says "engage". The script runs as it
// would for real, through the same builtins on a copy of the helper,
// but nothing reaches the game: each action is answered here with what
// the notebook predicts (dryrun_act.go). Moves along known warps are
// exact; trades are guessed from the last port report; what lies in a
// sector never seen, a fight or a theft can't be known, and the run
// stops there rather than invent it (fog of war: nothing is read that
// the player hasn't seen, so the game itself is never asked).

// Limits on a dry run: it runs on the helper's goroutine while the
// player waits for the preview.
const (
	maxDryActions = 200
	maxDryTime    = 300 * time.Millisecond
)

// dryKey holds a dry run's recorder on the script's thread.
const dryKey = "assist.dryrun"

// dryRun is one dry run under way.
type dryRun struct {
	h       *helper // the copy it runs on
	e       *scriptErrand
	rec     *dryRec
	kind    string // SceneKindPlan or SceneKindMove
	start   int    // where it starts
	turns0  int    // the turns left at the start, -1 unknown
	spent   int    // turns the predicted actions take
	beats   beats
	unknown []string
	capped  bool   // stopped at maxDryActions
	over    bool   // ended, or can't be predicted past here
	scans   int    // scans made, for a move scene's one line on them
	fog     dryFog // past the explored map (dryrun_fog.go)
}

// dryRec is what the script's path_to queries returned, kept on the
// script's goroutine and read on the helper's before the next request.
type dryRec struct {
	mu    sync.Mutex
	paths []pathAsked
}

type pathAsked struct {
	to   int
	path []int
}

// planScene is a draft's scene: its dry run.
func (h *helper) planScene(sc *Script) *Scene {
	return h.dryScene(sc, nil, SceneKindPlan, sc.Name)
}

// dryScene dry-runs sc with args (nil: its defaults) and makes the
// scene of it.
func (h *helper) dryScene(sc *Script, args *starlark.Dict, kind, title string) *Scene {
	c, cancel := h.dryCopy()
	defer cancel()
	d := &dryRun{h: c, kind: kind, start: c.w.Here, turns0: c.w.Turns(), rec: &dryRec{}}
	c.dry = d
	switch {
	case !c.runnable(sc):
		d.refuse(fmt.Sprintf("%s runs %s.", sc.Name, whereWords(sc)))
	case args == nil:
		a, err := c.scriptArgs(sc, nil)
		if err != nil {
			d.refuse(err.Error())
			break
		}
		d.run(sc, a)
	default:
		d.run(sc, copyDict(args))
	}
	return d.scene(title, sc.Hash)
}

// refuse is a run the helper wouldn't start, and why.
func (d *dryRun) refuse(why string) {
	d.beats.add(Beat{T: beatEnd, Label: why, Kind: NoteFailed})
	d.over = true
}

// run plays sc's main(args) against the predicted world.
func (d *dryRun) run(sc *Script, args *starlark.Dict) {
	e := newScriptErrand(sc, args)
	e.dry = dryBuiltins()
	e.setReserve(d.h.nb.Keep)
	e.panics, e.turnsAt = d.h.panics, d.turns0
	e.th = e.thread()
	e.th.SetLocal(dryKey, d.rec)
	d.e, d.h.errand = e, e
	defer e.close() // a run cut short ends the script's goroutine
	go e.run()
	timeout := time.NewTimer(maxDryTime)
	defer timeout.Stop()
	for !d.over {
		select {
		case r := <-e.req:
			d.serve(r)
		case <-timeout.C:
			d.stopHere("It ran too long to predict.")
		}
	}
}

// serve answers one request of the script's, as the helper's serve
// does, with predictions for its actions.
func (d *dryRun) serve(r scriptReq) {
	d.notePaths()
	c, e := d.h, d.e
	switch {
	case r.end != nil:
		d.ended(*r.end)
	case r.status != nil:
		e.reply(starlark.None, nil)
	case r.query != nil:
		e.reply(r.query(c))
	case e.acts >= maxDryActions:
		d.capped = true
		d.stopHere(fmt.Sprintf("It goes on past %d actions.", maxDryActions))
	case r.act != nil:
		p, err := r.act(c)
		switch {
		case err != nil:
			e.reply(nil, err)
		case p.settled != nil:
			e.reply(p.settled, nil)
		default:
			e.acts++
			if v := d.act(p); v != nil {
				e.reply(v, nil)
			}
		}
	case r.sub != nil:
		sub, refused, err := r.sub(c)
		if err != nil || refused.note != "" {
			e.reply(subResult(refused), err)
			return
		}
		e.acts++
		if en, ok := d.library(sub); ok {
			e.reply(subResult(en), nil)
		}
	}
}

// ended is how the script ended.
func (d *dryRun) ended(en end) {
	d.over = true
	d.beats.add(Beat{T: beatEnd, Label: en.note, Kind: cmpStr(en.kind, NoteDone), Turns: d.spent})
}

// stopHere ends the prediction at something it can't see past.
func (d *dryRun) stopHere(why string) {
	d.unknown = append(d.unknown, why)
	d.over = true
}

// spend takes an action's turns, or ends the run where the real one
// would end first: the player's turn reserve, or stop_on's turns.
func (d *dryRun) spend(turns int) bool {
	c := d.h
	left, keep := c.w.Turns(), d.e.reserve()
	if keep > 0 && left >= 0 && left-turns < keep {
		d.ended(done(fmt.Sprintf("Stopped: keep %s turns, %s left.", num(keep), num(left))))
		return false
	}
	if so := c.scriptStops(); so != nil && so.Turns > 0 && d.spent >= so.Turns {
		d.ended(done(fmt.Sprintf("Stopped: %s spent.", plural(d.spent, "turn"))))
		return false
	}
	d.spent += turns
	if left >= 0 {
		d.setTurns(max(left-turns, 0))
	}
	return true
}

// scene is the run as a scene document.
func (d *dryRun) scene(title, salt string) *Scene {
	if !d.over || d.beats.last().T != beatEnd {
		label := "The rest can't be predicted"
		if d.capped {
			label = "It goes on like this"
		}
		d.beats.add(Beat{T: beatEnd, Label: label, Turns: d.spent})
	}
	bs := []Beat(d.beats)
	if d.kind == SceneKindPlan {
		bs = fold(bs, d.capped)
	}
	if d.fog.used() {
		d.unknown = append(d.unknown, "Past the explored map the sectors are placeholders: illustrative, not real numbers.")
	}
	if d.scans > 0 && d.kind == SceneKindMove {
		d.unknown = append(d.unknown, "Each warp is scanned first: it stops at anything odd.")
	}
	return d.h.buildScene(d.kind, title, d.start, bs, strings.Join(dedupe(d.unknown), " "), salt)
}

func (bs beats) last() Beat {
	if len(bs) == 0 {
		return Beat{}
	}
	return bs[len(bs)-1]
}

func dedupe(xs []string) []string {
	var out []string
	for _, x := range xs {
		if !slices.Contains(out, x) {
			out = append(out, x)
		}
	}
	return out
}

func cmpStr(s, def string) string {
	if s == "" {
		return def
	}
	return s
}

// dryCopy is a copy of the helper for a dry run: the notebook and the
// ship as they stand, its own where the run changes them (the ship's
// sector, turns, credits, cargo, ports' stock, settings), so nothing it
// predicts reaches the real helper. It sends nothing and shows nothing.
func (h *helper) dryCopy() (*helper, func()) {
	ctx := h.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithCancel(ctx)
	w, self := *h.w, *h.self
	w.Ports = copyPorts(h.w.Ports)
	c := &helper{w: &w, self: &self, panics: h.panics, opts: h.opts, prompt: h.prompt, start: true, ctx: ctx,
		// Never read: later gives up when ctx ends.
		laters: make(chan func(*helper)), bestRefused: h.bestRefused, noScanner: h.noScanner,
		hasScanner: h.hasScanner, stoleNow: h.stoleNow, at: h.at, left: h.left,
		scannedAt: h.scannedAt, holoAt: h.holoAt, views: maps.Clone(h.views),
		densities: maps.Clone(h.densities), cleared: maps.Clone(h.cleared),
		course: course{to: h.course.to, path: slices.Clone(h.course.path)}}
	c.opts.Writer, c.opts.Answerer, c.opts.Scripts, c.opts.Stars = nil, nil, nil, nil
	if b, err := json.Marshal(h.nb); err == nil {
		_ = json.Unmarshal(b, &c.nb)
	}
	c.asks = map[int]map[string]int{}
	for s, m := range h.asks {
		c.asks[s] = maps.Clone(m)
	}
	return c, cancel
}

func copyPorts(ports map[int]*world.PortInfo) map[int]*world.PortInfo {
	out := make(map[int]*world.PortInfo, len(ports))
	for s, p := range ports {
		cp := *p
		cp.Report = slices.Clone(p.Report)
		out[s] = &cp
	}
	return out
}

// copyDict is a script's answers for a second run of it.
func copyDict(d *starlark.Dict) *starlark.Dict {
	out := starlark.NewDict(d.Len())
	for _, kv := range d.Items() {
		out.SetKey(kv[0], kv[1])
	}
	return out
}

// setTurns, setCredits and setCargo change the copy's ship, in the
// world and the status alike, never through a pointer the real helper
// shares.
func (d *dryRun) setTurns(n int) {
	d.h.w.Status.Turns, d.h.self.Status.Turns = &n, &n
}

func (d *dryRun) setCredits(n int64) {
	d.h.w.Status.Credits, d.h.self.Status.Credits = &n, &n
}

func (d *dryRun) setCargo(cg events.Cargo) {
	a, b := cg, cg
	d.h.w.Status.Cargo, d.h.self.Status.Cargo = &a, &b
	if hs := d.h.self.Status.Holds; hs != nil {
		empty := max(*hs-cg.FuelOre-cg.Organics-cg.Equipment-colonists(d.h), 0)
		d.h.w.Status.HoldsEmpty, d.h.self.Status.HoldsEmpty = &empty, &empty
	}
}

func (d *dryRun) setHere(s int) {
	d.h.w.Here = s
	d.h.w.Status.Sector, d.h.self.Status.Sector = &s, &s
}

func colonists(h *helper) int {
	if n := h.self.Status.Colonists; n != nil {
		return *n
	}
	return 0
}
