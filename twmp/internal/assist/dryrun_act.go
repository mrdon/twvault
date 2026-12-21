package assist

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/canonical/starlark/starlark"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/assist/probeplan"
)

// A dry run's answers to the script's actions: what the notebook
// predicts each will do. Each returns the action's result for the
// script, or nil when the prediction stops there.

// act predicts one action.
func (d *dryRun) act(p *pending) starlark.Value {
	if p.move {
		return d.move(p)
	}
	a := p.s.action
	switch a {
	case "plot":
		return d.plot(p)
	case "trade":
		return d.trade(p)
	case "scan":
		return d.scan(p)
	case "buy":
		return d.buy(p)
	case "game_status":
		d.stopHere("Where the StarDock is: the game's info (V) shows it if the sysop allows.")
		return nil
	case "info", "port_report", "warps", "avoid", "mail", "announce":
		return d.ok(a, 0)
	case "land", "liftoff", "escape", "planet", "claim", "build_citadel", "treasury", "planet_warp",
		"planet_defense", "planet_shields", "remain", "evict", "jettison", "deploy", "bank", "genesis",
		"destroy_planet", "planet_scan", "commission", "buy_ship", "probe",
		"underground_password", "underground_bounty", "police_bounty":
		return d.other(p)
	}
	// A fight or a theft: what comes of it is the game's to say.
	d.beats.add(Beat{T: beatRisk, At: d.h.w.Here, Why: actWords(p) + ": what happens can't be predicted"})
	d.stopHere(fmt.Sprintf("What comes of %s.", actWords(p)))
	return nil
}

// ok is a done the script gets for an action the run predicts went as
// asked.
func (d *dryRun) ok(action string, turns int) starlark.Value {
	if !d.spend(turns) {
		return nil
	}
	return d.done(&events.Done{Action: action, OK: true})
}

func (d *dryRun) done(dn *events.Done) starlark.Value {
	c := d.h
	if dn.Sector == nil {
		here := c.w.Here
		dn.Sector = &here
	}
	return c.doneValue(dn, fightFields(c, c.markFight()))
}

// notOK is an action the notebook says fails, and why (a reason of
// the event API's).
func (d *dryRun) notOK(action, reason string) starlark.Value {
	return d.done(&events.Done{Action: action, Reason: reason})
}

// other is an action whose result the run takes on trust: a land, a
// deploy, a probe. It shows, and the prompt follows it.
func (d *dryRun) other(p *pending) starlark.Value {
	c, a := d.h, p.s.action
	turns := 0
	switch a {
	case "land":
		turns = cmpOr(c.nb.Cost["land"], 1)
		c.prompt = events.PromptPlanet
	case "liftoff", "escape":
		c.prompt = events.PromptCommand
	case "probe":
		d.unknown = append(d.unknown, "What the probes show.")
	}
	if a != "escape" {
		d.beats.add(Beat{T: beatAct, At: c.w.Here, Label: actWords(p)})
	}
	return d.ok(a, turns)
}

// move is one warp toward p.to along the game's course, as the
// helper's own move does (course.go towardsThrough).
func (d *dryRun) move(p *pending) starlark.Value {
	c := d.h
	here := c.w.Here
	switch {
	case c.prompt != events.PromptCommand:
		return moveResult(here, wrongPrompt("move", c.prompt), events.ReasonWrongPrompt)
	case here == p.to:
		return moveResult(here, "", "")
	case d.fog.lost || p.to < 0:
		return d.moveInFog(p.to)
	}
	path := d.course(p.to)
	if path == nil {
		d.noCourse(p.to)
		return nil
	}
	if s := c.offCourse(path[1:], c.scanner() == "holo", p.through); s != 0 {
		d.beats.add(Beat{T: beatAvoid, At: s, Why: c.keepsOut(s)})
		return moveResult(here, c.notGoing(p.to, s), ReasonHazard)
	}
	n := path[1]
	if !d.warp(n) {
		return nil
	}
	return d.done(&events.Done{Action: "move", OK: true, Sector: &n})
}

// noCourse ends the run at a move the notebook knows no way for: the
// game's computer knows every warp, so it may well find one.
func (d *dryRun) noCourse(to int) {
	d.beats.add(Beat{T: beatRisk, At: d.h.w.Here, Why: fmt.Sprintf("no known course to %d", to)})
	d.stopHere(fmt.Sprintf("The course to %d: only the game's computer knows it.", to))
}

// warp flies one warp to n. Entering a sector never seen no longer
// ends the prediction: past it the run goes on with placeholders
// (dryrun_fog.go), each beat marked a guess.
func (d *dryRun) warp(n int) bool {
	c := d.h
	turns := cmpOr(c.nb.PerWarp, 1)
	if !d.spend(turns) {
		return false
	}
	from, guess := c.w.Here, d.guessed(n)
	fresh := n < 0 && !slices.Contains(d.fog.trail, n) && !d.fog.inPair(n) && len(d.fog.neighbours(n)) == 0
	mv := Beat{T: beatMove, Path: []int{from, n}, Turns: turns, Guess: guess}
	if t := d.fog.trail; guess && len(t) > 1 && t[len(t)-2] == n && !(d.fog.inPair(n) && d.fog.inPair(from)) {
		mv.Label = "back the way it came"
	}
	d.setHere(n)
	d.beats.add(mv)
	switch {
	case fresh:
		d.beats.add(Beat{T: beatExplore, At: n, Label: "unknown sector", Guess: true})
	case n > 0 && c.sectorView(n) == nil:
		d.beats.add(Beat{T: beatExplore, At: n, Label: "the map ends here; past it is a guess"})
	}
	d.arrived(from, n)
	return true
}

// course is the game's course from here to a sector, here first, as
// the helper would fly it: the course last plotted, one warp next door,
// else what the game's plotter would give over the warps the player
// knows (it goes round only what the game avoids).
func (d *dryRun) course(to int) []int {
	c := d.h
	if p := c.courseTo(to); p != nil {
		return p
	}
	here := c.w.Here
	if slices.Contains(warpsOf(c.w, here), to) {
		return []int{here, to}
	}
	p := d.gameCourse(here, to)
	c.keepCourse(p)
	return p
}

func (d *dryRun) gameCourse(from, to int) []int {
	c := d.h
	if from == to {
		return []int{from}
	}
	return probeplan.Courses(c.routeGraph(func(s int) bool { return !c.w.Avoids[s] }), from).Path(to)
}

// plot is the computer's course, predicted.
func (d *dryRun) plot(p *pending) starlark.Value {
	c := d.h
	to, _ := p.s.args["to"].(int)
	path := c.courseTo(to)
	if path == nil {
		path = d.gameCourse(c.w.Here, to)
	}
	if path == nil {
		d.noCourse(to)
		return nil
	}
	c.keepCourse(path)
	if len(path) > 1 {
		if s := c.hardHazard(path[1:]); s != 0 {
			d.beats.add(Beat{T: beatAvoid, At: s, Why: c.keepsOut(s)})
		}
	}
	return d.done(&events.Done{Action: "plot", OK: true, Path: path})
}

// scan is a long range scan: what it shows can't be known, so the run
// carries on as if it showed nothing new.
func (d *dryRun) scan(p *pending) starlark.Value {
	c := d.h
	kind, _ := p.s.args["kind"].(string)
	if c.noScannerKnown() || kind == "holo" && c.scanner() == "density" {
		return d.notOK("scan", events.ReasonRefused)
	}
	d.scans++
	if d.kind == SceneKindPlan {
		d.beats.add(Beat{T: beatScan, At: c.w.Here, Label: kind + " scan"})
		if so := c.scriptStops(); so != nil && (so.Density || so.Anomaly) {
			d.unknown = append(d.unknown, "What the scans show: it stops at anything unexplained.")
		}
	}
	return d.ok("scan", c.cost(p.s))
}

// notePaths turns the path_to answers since the last request into
// avoid beats: where the way round differs from the game's own course
// because of a sector the helper keeps out of.
func (d *dryRun) notePaths() {
	d.rec.mu.Lock()
	asked := d.rec.paths
	d.rec.paths = nil
	d.rec.mu.Unlock()
	c := d.h
	for _, q := range asked {
		if len(q.path) < 2 {
			continue
		}
		direct := d.gameCourse(q.path[0], q.to)
		if len(direct) < 2 || slices.Equal(direct, q.path) {
			continue
		}
		if s := c.offCourse(direct[1:], false, nil); s != 0 {
			d.beats.add(Beat{T: beatAvoid, At: s, Why: c.keepsOut(s), Instead: q.path})
		}
	}
}

func (r *dryRec) add(to int, path []int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.paths = append(r.paths, pathAsked{to: to, path: path})
}

// dryBuiltins are the builtins with path_to recorded.
var dryBuiltins = sync.OnceValue(func() starlark.StringDict {
	d := starlark.StringDict{}
	for k, v := range builtins() {
		d[k] = v
	}
	orig := d["path_to"]
	d["path_to"] = starlark.NewBuiltinWithSafety("path_to", scriptSafety, func(th *starlark.Thread, _ *starlark.Builtin, args starlark.Tuple, kw []starlark.Tuple) (starlark.Value, error) {
		v, err := starlark.Call(th, orig, args, kw)
		rec, _ := th.Local(dryKey).(*dryRec)
		if err != nil || rec == nil || len(args) == 0 {
			return v, err
		}
		to, _ := starlark.AsInt32(args[0])
		var path []int
		for _, x := range iterable(v) {
			n, _ := starlark.AsInt32(x)
			path = append(path, n)
		}
		rec.add(to, path)
		return v, err
	})
	return d
})

// actWords names an action for a beat: "deploy 50 fighters".
func actWords(p *pending) string {
	a, args := p.s.action, p.s.args
	switch a {
	case "land":
		if n, ok := args["name"].(string); ok {
			return "land on " + n
		}
		if n, ok := args["planet"].(int); ok {
			return fmt.Sprintf("land on planet %d", n)
		}
	case "deploy":
		return fmt.Sprintf("deploy %v %v", args["count"], args["item"])
	case "probe":
		return fmt.Sprintf("probe to %v", args["sector"])
	case "attack":
		if who, ok := args["who"].(string); ok {
			return "attack " + who
		}
	case "steal":
		return fmt.Sprintf("steal %v", product(fmt.Sprint(args["product"])))
	}
	return strings.ReplaceAll(a, "_", " ")
}

// sortedNames is a map's keys in order, so a run is the same each time.
func sortedNames(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
