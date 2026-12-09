package assist

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"

	"go.starlark.net/starlark"
	"go.starlark.net/syntax"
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

// Limits on a script: its size, the Starlark steps of one run (its
// whole run: queries cost few, loops many) and the actions one run may
// send, so a runaway script ends instead of spending the player's day.
const (
	MaxScriptSource  = 64 << 10
	maxScriptSteps   = 2_000_000
	maxScriptActions = 500
	maxScriptAsks    = 6
	maxScriptName    = 40
)

// Script is a player's script, read and checked: what it says of
// itself in meta, and its source.
type Script struct {
	ID          string // the store's; "" for a draft not saved
	Name        string
	Description string
	When        string
	Sectors     []int
	Asks        []ScriptAsk
	Source      string
	Hash        string // sha256 of Source, hex: names exactly what ran
	Builtin     bool   // one of the helper's own (bundled.go): read-only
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
	// default). Off with "remember": False, and for "kind": "sector":
	// a destination is new each time.
	Remember bool
}

// fileOptions are the Starlark dialect scripts are written in: while
// loops are allowed (until the hold is full...), recursion and
// top-level loops are not.
var fileOptions = &syntax.FileOptions{While: true}

// ParseScript reads a script's source: it must parse, define meta with
// a name and main, and declare a known condition. Running its top level
// is cheap and harmless: the builtins refuse outside main.
func ParseScript(src string) (*Script, error) {
	if len(src) > MaxScriptSource {
		return nil, fmt.Errorf("The script is over %d KB.", MaxScriptSource>>10)
	}
	th := &starlark.Thread{Name: "parse", Print: func(*starlark.Thread, string) {}}
	th.SetMaxExecutionSteps(maxScriptSteps / 20)
	g, err := starlark.ExecFileOptions(fileOptions, th, "script.star", src, builtins())
	if err != nil {
		return nil, fmt.Errorf("Script error: %s", scriptError(err))
	}
	if fn, ok := g["main"].(*starlark.Function); !ok || fn.NumParams() != 1 {
		return nil, errors.New("The script needs a def main(answers).")
	}
	md, ok := g["meta"].(*starlark.Dict)
	if !ok {
		return nil, errors.New(`The script needs a meta = {"name": ...} dict.`)
	}
	sc := &Script{Source: src, When: WhenCommand}
	sum := sha256.Sum256([]byte(src))
	sc.Hash = hex.EncodeToString(sum[:])
	if sc.Name, err = metaString(md, "name"); err != nil {
		return nil, err
	}
	sc.Name = strings.TrimSpace(sc.Name)
	if sc.Name == "" || len(sc.Name) > maxScriptName {
		return nil, fmt.Errorf("meta's name: 1 to %d characters.", maxScriptName)
	}
	if sc.Description, err = metaString(md, "description"); err != nil {
		return nil, err
	}
	if w, err := metaString(md, "when"); err != nil {
		return nil, err
	} else if w != "" {
		if !slices.Contains(Whens, w) {
			return nil, fmt.Errorf("meta's when: one of %s.", strings.Join(Whens, ", "))
		}
		sc.When = w
	}
	if v, ok, _ := md.Get(starlark.String("sectors")); ok {
		for _, x := range iterable(v) {
			n, err := starlark.AsInt32(x)
			if err != nil || n < 1 {
				return nil, errors.New("meta's sectors: a list of sector numbers.")
			}
			sc.Sectors = append(sc.Sectors, n)
		}
	}
	if sc.Asks, err = metaAsks(md); err != nil {
		return nil, err
	}
	return sc, nil
}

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
		if r, ok, _ := d.Get(starlark.String("remember")); ok && r == starlark.False {
			a.Remember = false
		}
		if k, err := metaString(d, "kind"); err != nil {
			return nil, err
		} else if k == "sector" {
			a.Number, a.Remember = true, false
		} else if k != "" {
			return nil, fmt.Errorf("Ask %s: the only kind is sector.", a.ID)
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
// dict: a number where the default is one, else the text. def is each
// ask's default as offered (the last answer, when remembered).
func (sc *Script) answers(given []string, def func(ScriptAsk) string) (*starlark.Dict, []string, error) {
	d := starlark.NewDict(len(sc.Asks))
	var got []string
	for i, a := range sc.Asks {
		s := answer(given, i)
		if s == "" {
			s = def(a)
		}
		if len(a.Choices) > 0 && s != "" {
			j := slices.IndexFunc(a.Choices, func(c string) bool { return strings.EqualFold(c, s) })
			if j < 0 {
				return nil, nil, fmt.Errorf("%s: one of %s.", a.Prompt, strings.Join(a.Choices, ", "))
			}
			s = a.Choices[j]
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
