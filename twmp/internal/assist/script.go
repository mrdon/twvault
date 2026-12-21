package assist

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/canonical/starlark/starlark"

	"github.com/mrdon/twvault/internal/events"
)

// Players' own scripts: Starlark files that run as one more errand,
// through the same steps (and so the same safety: one warp at a time
// around hazards, the turn reserve, stop when hurt, Esc) as the
// built-in ones. Starlark has no clock, randomness or I/O, and the
// builtins below are all a script gets, so a script sees only the
// player's own notebook (fog of war) and acts only through the game's
// named actions, which the call's recording keeps like any other.
//
// A script declares itself in a top-level meta dict and does its work
// in main(answers):
//
//	meta = {
//	    "name": "Sell and return",
//	    "description": "Sell everything here, then go home.",
//	    "when": "at_port",            # at_command (default), at_port, at_stardock, on_planet
//	    "runs_from": ["planet"],      # optional: more prompts it starts from, or "any"
//	    "sectors": [],                # optional: only in these sectors
//	    "asks": [{"id": "home", "prompt": "Home sector", "default": 1}],
//	}
//
//	def main(answers):
//	    trade(sell = ["fuel_ore", "organics", "equipment"])
//	    goto(answers["home"])

// Conditions a script is offered under ("when"). The helper never
// travels to satisfy one: the item shows only while it holds.
const (
	WhenCommand  = "at_command"  // at the command prompt (default)
	WhenPort     = "at_port"     // at the command prompt in a sector with a trading port
	WhenStardock = "at_stardock" // at the command prompt in the StarDock's sector
	WhenPlanet   = "on_planet"   // landed on one of the player's own planets
)

// Whens is every condition, for a front end's help.
var Whens = []string{WhenCommand, WhenPort, WhenStardock, WhenPlanet}

// "when" is a script's main prompt: where it is listed. meta's
// "runs_from" names more prompts it can start from (a list of these,
// or "any"): there it isn't listed, so the menu stays short, but More
// scripts… offers it, and the script adapts to where it starts
// (prompt(), to_command()). The prompts are the events' kinds the
// helper waits idle at; the answer prompts (yes/no, numbers, a port's
// haggle) are mid-question and never start one.
var RunsFroms = []string{events.PromptCommand, events.PromptPlanet, events.PromptCitadel,
	events.PromptStardock, events.PromptComputer, events.PromptCorp}

// runsFromAny is runs_from's word for every prompt in RunsFroms.
const runsFromAny = "any"

// mainPrompt is the prompt a script's when lists it at.
func (sc *Script) mainPrompt() string {
	if sc.When == WhenPlanet {
		return events.PromptPlanet
	}
	return events.PromptCommand
}

// metaRunsFrom reads meta's runs_from: "any", a prompt, or a list of
// prompts.
func metaRunsFrom(md *starlark.Dict) ([]string, error) {
	v, ok, _ := md.Get(starlark.String("runs_from"))
	if !ok || v == starlark.None {
		return nil, nil
	}
	bad := fmt.Errorf(`meta's runs_from: "any" or a list of prompts (%s).`, strings.Join(RunsFroms, ", "))
	var names []string
	if s, ok := starlark.AsString(v); ok {
		names = []string{s}
	} else if xs := iterable(v); xs != nil {
		for _, x := range xs {
			s, ok := starlark.AsString(x)
			if !ok {
				return nil, bad
			}
			names = append(names, s)
		}
	} else {
		return nil, bad
	}
	var out []string
	for _, n := range names {
		switch {
		case n == runsFromAny:
			return slices.Clone(RunsFroms), nil
		case !slices.Contains(RunsFroms, n):
			return nil, bad
		case !slices.Contains(out, n):
			out = append(out, n)
		}
	}
	return out, nil
}

// Limits on a script: its size, the Starlark steps of one run (its
// whole run: queries cost few, loops many) and the actions one run may
// send, so a runaway script ends instead of spending the player's day.
const (
	MaxScriptSource  = 64 << 10
	maxScriptSteps   = 2_000_000
	maxScriptAllocs  = 64 << 20 // bytes a run may allocate, all told
	maxScriptActions = 500
	// maxScriptCompute is the longest the helper waits on a script
	// between its calls; the step budget normally ends it far sooner.
	maxScriptCompute = 5 * time.Second
	maxScriptAsks    = 6
	maxScriptName    = 40
)

// StopOn is what stops a script besides Esc and the turn reserve (meta's
// "stop_on": a dict, each key optional). The helper's own menu scripts
// stop only on damage, as its errands always have: they have their own
// asks for how long to go.
type StopOn struct {
	Damage  bool // the ship hurt: mines, fighters, a quasar cannon
	Turns   int  // this many turns spent by the run; 0: no limit
	Density bool // a scan shows a density nothing known explains
	Anomaly bool // a scan shows an anomaly or a nav hazard
}

// DefaultStopOn is a player's script's, before its meta says otherwise.
// Density is off: moves already route around a sector a scan suspects
// (likely someone's ship), so an explore keeps going around it rather
// than stopping; the note still says what was skipped. Players asked
// for exactly that, again and again (Bridge, 2026-12-21).
var DefaultStopOn = StopOn{Damage: true, Turns: 100, Anomaly: true}

// Script is a player's script, read and checked: what it says of
// itself in meta, and its source.
type Script struct {
	ID          string // the store's; "" for a draft not saved
	Name        string
	Description string
	When        string
	RunsFrom    []string // more prompts it can start from (meta's runs_from)
	Sectors     []int
	StopOn      StopOn
	Asks        []ScriptAsk
	Source      string
	Hash        string            // sha256 of Source, hex: names exactly what ran
	Builtin     bool              // one of the helper's own (bundled.go): read-only
	prog        *starlark.Program // compiled, never yet run (script_parse.go)
}

// ScriptAsk is a question a script puts before it runs; the answer is
// main's answers[ID]. A whole-number default makes the answer a number.
type ScriptAsk struct {
	ID      string
	Prompt  string
	Default string
	Number  bool
	Choices []string
	// Remember: the player's last answer becomes the default (the
	// default). Off with "remember": False; for "kind": "sector" off
	// unless "remember": True (a destination is new each time).
	Remember bool
	// Kind "planet" picks one of the player's planets (script_planets.go):
	// the helper fills the choices, main gets the planet's record.
	// MinCitadel offers only those with a citadel of that level or
	// more; Optional adds None.
	Kind       string
	MinCitadel int
	Optional   bool
}

// Ask kinds.
const (
	askSector = "sector"
	askPlanet = "planet"
)

func metaString(md *starlark.Dict, key string) (string, error) {
	v, ok, _ := md.Get(starlark.String(key))
	if !ok || v == starlark.None {
		return "", nil
	}
	s, ok := starlark.AsString(v)
	if !ok {
		return "", fmt.Errorf("meta's %s must be a string.", key)
	}
	return s, nil
}

func metaAsks(md *starlark.Dict) ([]ScriptAsk, error) {
	v, ok, _ := md.Get(starlark.String("asks"))
	if !ok || v == starlark.None {
		return nil, nil
	}
	var out []ScriptAsk
	for _, x := range iterable(v) {
		d, ok := x.(*starlark.Dict)
		if !ok {
			return nil, errors.New(`meta's asks: a list of {"id": ..., "prompt": ...}.`)
		}
		a := ScriptAsk{Remember: true}
		var err error
		if a.ID, err = metaString(d, "id"); err != nil || a.ID == "" {
			return nil, errors.New("Each ask needs an id.")
		}
		if a.Prompt, err = metaString(d, "prompt"); err != nil {
			return nil, err
		}
		if a.Prompt == "" {
			a.Prompt = a.ID
		}
		if def, ok, _ := d.Get(starlark.String("default")); ok && def != starlark.None {
			switch def := def.(type) {
			case starlark.Int:
				a.Number, a.Default = true, def.String()
			case starlark.String:
				a.Default = string(def)
			default:
				return nil, fmt.Errorf("Ask %s: the default is a number or a string.", a.ID)
			}
		}
		r, said, _ := d.Get(starlark.String("remember"))
		if said && r == starlark.False {
			a.Remember = false
		}
		if a.Kind, err = metaString(d, "kind"); err != nil {
			return nil, err
		}
		switch a.Kind {
		case "":
		case askSector:
			// A destination is new each time: remembered only when the
			// script says so (a home or source sector that stays put).
			a.Number, a.Remember = true, said && r == starlark.True
		case askPlanet:
			if err := planetAsk(d, &a); err != nil {
				return nil, err
			}
		default:
			return nil, fmt.Errorf("Ask %s: kind is sector or planet.", a.ID)
		}
		if a.Kind != askPlanet {
			for _, k := range []string{"citadel", "optional"} {
				if _, ok, _ := d.Get(starlark.String(k)); ok {
					return nil, fmt.Errorf(`Ask %s: %s is for "kind": "planet".`, a.ID, k)
				}
			}
		}
		if c, ok, _ := d.Get(starlark.String("choices")); ok {
			for _, x := range iterable(c) {
				s, ok := starlark.AsString(x)
				if !ok {
					return nil, fmt.Errorf("Ask %s: choices are strings.", a.ID)
				}
				a.Choices = append(a.Choices, s)
			}
		}
		out = append(out, a)
	}
	if len(out) > maxScriptAsks {
		return nil, fmt.Errorf("At most %d asks.", maxScriptAsks)
	}
	return out, nil
}

// iterable is a list or tuple's elements, nil for anything else.
func iterable(v starlark.Value) []starlark.Value {
	it, ok := v.(starlark.Indexable)
	if !ok {
		return nil
	}
	out := make([]starlark.Value, it.Len())
	for i := range out {
		out[i] = it.Index(i)
	}
	return out
}

// scriptError is a Starlark error in a line a player can act on:
// where, and what.
func scriptError(err error) string {
	var ee *starlark.EvalError
	if errors.As(err, &ee) {
		// The innermost frame of the script's own (a builtin has no line).
		for i := len(ee.CallStack) - 1; i >= 0; i-- {
			if pos := ee.CallStack[i].Pos; pos.Line > 0 {
				return fmt.Sprintf("line %d: %s", pos.Line, ee.Msg)
			}
		}
		return ee.Msg
	}
	return strings.TrimPrefix(err.Error(), "script.star:")
}

// answers reads the player's answers to a script's asks into main's
// dict: a number where the default is one, a planet's record for a
// planet pick, else the text. offer is each ask as put to the player
// now (its default the last answer, when remembered; a planet pick's
// choices the player's planets); planet reads a planet pick's answer
// into the planet's record and the key to remember it by.
func (sc *Script) answers(given []string, offer func(ScriptAsk) Ask,
	planet func(ScriptAsk, string) (starlark.Value, string, error)) (*starlark.Dict, []string, error) {
	d := starlark.NewDict(len(sc.Asks))
	var got []string
	for i, a := range sc.Asks {
		q := offer(a)
		s := answer(given, i)
		if s == "" {
			s = q.Default
		}
		if a.Kind == askPlanet {
			v, key, err := planet(a, s)
			if err != nil {
				return nil, nil, err
			}
			d.SetKey(starlark.String(a.ID), v)
			got = append(got, key)
			continue
		}
		if len(q.Choices) > 0 && s != "" {
			j := slices.IndexFunc(q.Choices, func(c string) bool { return strings.EqualFold(c, s) })
			if j < 0 {
				return nil, nil, fmt.Errorf("%s: one of %s.", a.Prompt, strings.Join(q.Choices, ", "))
			}
			s = q.Choices[j]
		}
		var v starlark.Value = starlark.String(s)
		if a.Number {
			var n int
			if _, err := fmt.Sscan(s, &n); err != nil {
				return nil, nil, fmt.Errorf("%s: a number.", a.Prompt)
			}
			v = starlark.MakeInt(n)
		}
		d.SetKey(starlark.String(a.ID), v)
		got = append(got, s)
	}
	return d, got, nil
}
