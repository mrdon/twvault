package assist

import (
	"fmt"
	"maps"
	"strconv"

	"github.com/canonical/starlark/starlark"

	"github.com/mrdon/twvault/internal/events"
)

// Library calls run one of the helper's own errands to its end, as the
// menu's items do: each turns its arguments into the item's answers and
// builds the errand the same way (buildErrand), so a script and the
// menu can't differ in what an errand checks or does.
var libraries = map[string]builtinFn{
	"explore": library("explore", func(args starlark.Tuple, kw []starlark.Tuple) (string, string, []string, error) {
		n, blind := defaultExplore, false
		err := starlark.UnpackArgs("explore", args, kw, "n?", &n, "blind?", &blind)
		return "explore", "", []string{yesNo(blind), strconv.Itoa(n)}, err
	}),
	"goto": library("goto", func(args starlark.Tuple, kw []starlark.Tuple) (string, string, []string, error) {
		var n int
		err := starlark.UnpackArgs("goto", args, kw, "n", &n)
		return "goto", "", []string{strconv.Itoa(n)}, err
	}),
	"pair": library("pair", func(args starlark.Tuple, kw []starlark.Tuple) (string, string, []string, error) {
		var a, b int
		rounds := defaultRounds
		var stopAt starlark.Value = starlark.None
		err := starlark.UnpackArgs("pair", args, kw, "a", &a, "b", &b, "rounds?", &rounds, "stop_at?", &stopAt)
		return "pair", fmt.Sprintf("%d:%d", a, b), []string{strconv.Itoa(rounds), optional(stopAt)}, err
	}),
	"colonize": library("colonize", func(args starlark.Tuple, kw []starlark.Tuple) (string, string, []string, error) {
		var sector, number int
		var name string
		var trips, workOn starlark.Value = starlark.None, starlark.None
		err := starlark.UnpackArgs("colonize", args, kw, "sector", &sector, "planet", &number, "name?", &name,
			"trips?", &trips, "work_on?", &workOn)
		return "colonize", fmt.Sprintf("%d:%d:%s", sector, number, name), []string{optional(trips), optional(workOn)}, err
	}),
	"trade_here": library("trade_here", func(args starlark.Tuple, kw []starlark.Tuple) (string, string, []string, error) {
		var buy starlark.Value = starlark.None
		err := starlark.UnpackArgs("trade_here", args, kw, "buy?", &buy)
		return "trade", "", []string{optional(buy)}, err
	}),
	"trade_to": library("trade_to", func(args starlark.Tuple, kw []starlark.Tuple) (string, string, []string, error) {
		var to int
		err := starlark.UnpackArgs("trade_to", args, kw, "sector", &to)
		return "tradeto", strconv.Itoa(to), nil, err
	}),
	"send_probes": library("send_probes", func(args starlark.Tuple, kw []starlark.Tuple) (string, string, []string, error) {
		n := 1
		var to starlark.Value = starlark.None
		err := starlark.UnpackArgs("send_probes", args, kw, "n?", &n, "to?", &to)
		return "probe", "", []string{strconv.Itoa(n), optional(to)}, err
	}),
}

// library makes a library call: args reads its arguments as an item's
// kind, the rest of its ID and its answers.
func library(name string, args func(starlark.Tuple, []starlark.Tuple) (kind, rest string, answers []string, err error)) builtinFn {
	return func(e *scriptErrand, a starlark.Tuple, kw []starlark.Tuple) (starlark.Value, error) {
		kind, rest, answers, err := args(a, kw)
		if err != nil {
			return nil, err
		}
		return e.call(scriptReq{call: callString(name, a, kw), sub: func(h *helper) (errand, end, error) {
			if e.prepared != nil && e.preparedFor == name {
				p := e.prepared
				e.prepared = nil // once: the menu built it for this call
				return p, end{}, nil
			}
			if h.prompt != events.PromptCommand {
				// Every errand starts at the command prompt.
				return nil, fail(wrongPrompt(name, h.prompt)).because(events.ReasonWrongPrompt), nil
			}
			var built errand
			h.quietly(func() { built, _, err = h.buildErrand(kind, rest, answers) })
			if err != nil {
				refused := fail(err.Error()) // refused, as the menu would
				if _, ok := err.(*lowError); ok {
					refused = refused.because(ReasonLow)
				}
				return nil, refused, nil
			}
			return built, end{}, nil
		}})
	}
}

// quietly runs f without it changing the defaults the menu offers next
// (remember.go): those are the player's answers, not a script's.
func (h *helper) quietly(f func()) {
	last, trips, group := maps.Clone(h.nb.Last), h.nb.Trips, h.nb.Group
	f()
	h.nb.Last, h.nb.Trips, h.nb.Group = last, trips, group
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

// optional is an argument as an answer: "" (the default) for None.
func optional(v starlark.Value) string {
	if v == starlark.None {
		return ""
	}
	if s, ok := starlark.AsString(v); ok {
		return s
	}
	return v.String()
}
