package assist

import (
	"fmt"
	"strings"

	"github.com/canonical/starlark/starlark"
)

// The rest of the player's actions, for scripts: a script can do
// anything the player can at the keyboard, fighting included. Each is
// one named action of the event API (docs/events.md, "Named actions"),
// its arguments passed through as the script gives them; the game
// layer checks them and the prompt each starts from. This table is the
// one list: the builtins, the lint's parameters and ScriptAPI's
// section on them all come from it.

// gameParam is one argument of a game action.
type gameParam struct {
	name string
	kind string // "int", "str", "bool", "amount" (a number or a word such as "max"/"all")
	opt  bool
}

type gameAction struct {
	name   string // the builtin's, and the event API action's
	params []gameParam
	doc    string
}

func p(name, kind string) gameParam   { return gameParam{name, kind, false} }
func opt(name, kind string) gameParam { return gameParam{name, kind, true} }

var gameActions = []gameAction{
	// Fighting.
	{name: "attack", params: []gameParam{opt("who", "str"), opt("fighters", "amount")},
		doc: `at the command prompt, attack who's ship: a trader's, an alien's or a Ferrengi's, good or evil, named as sector().traders shows it; never a Federal ship (an error). Good ones cost alignment; .reason "refused" when FedSpace's Captain Zyrain forbids it (a good, new ship). At an encounter (a move blocked), the fighters or ship that stopped it. fighters: a number or "max" (default). Ends back at the encounter while fighters are left; .reason "no_target" when who isn't here`},
	{name: "attack_port", params: []gameParam{p("fighters", "amount"), opt("rounds", "int")},
		doc: `attack the port here: fighters per round (a number or "max"), rounds (default 1)`},
	{name: "photon", params: []gameParam{p("sector", "int")},
		doc: `fire a photon missile into a sector next door`},
	{name: "deploy", params: []gameParam{p("item", "str"), p("count", "int"), opt("mode", "str")},
		doc: `leave "fighters" or "mines" here: count is the total to leave; fighters' mode "defensive" (default), "offensive" or "toll"`},
	{name: "retreat", doc: `at an encounter: retreat (fighters: back where the ship came from; a hail: flee, which can fail)`},
	{name: "surrender", doc: `at a ship's hail: surrender the cargo`},
	{name: "pay_toll", doc: `at toll fighters: pay`},
	{name: "escape", doc: `back to the command prompt from any prompt, spending nothing (at an encounter it ends blocked: choose attack, retreat or pay_toll)`},
	// Crime.
	{name: "steal", params: []gameParam{p("product", "str"), opt("count", "amount")},
		doc: `steal a product from the port here: count a number or "max" (every empty hold), never more than the port has on dock. .stolen is the holds the game took: fewer than asked when its swipe prompt reads only two digits (99 at most). .reason "busted" when caught, or, sending nothing, at a port that busted the player before, or, in a game that remembers the last steal (last_steal().remembered), where they last stole or robbed this call (a sure bust)`},
	{name: "rob", params: []gameParam{opt("credits", "amount")},
		doc: `rob the port here of credits (a number, or "max": what it likely has). .reason "busted" as for steal`},
	// Planets.
	{name: "claim", params: []gameParam{opt("corp", "bool")}, doc: `landed: claim the planet (corp: for your corporation)`},
	{name: "planet_scan", doc: `scan the planets here (a planet scanner)`},
	{name: "build_citadel", doc: `landed: build or upgrade the citadel`},
	{name: "treasury", params: []gameParam{opt("deposit", "amount"), opt("withdraw", "amount")},
		doc: `in a citadel: deposit or withdraw credits (or "all")`},
	{name: "planet_warp", params: []gameParam{p("sector", "int")}, doc: `in a citadel: move the planet to a sector`},
	{name: "planet_defense", params: []gameParam{opt("military", "int"), opt("atmos", "int"), opt("sector", "int")},
		doc: `in a citadel: set the planet's defenses, percents 0-100`},
	{name: "planet_shields", params: []gameParam{opt("leave", "amount"), opt("take", "amount")},
		doc: `in a citadel: leave or take planetary shields (or "max")`},
	{name: "remain", params: []gameParam{opt("trade", "bool")}, doc: `in a citadel: stay the night there`},
	{name: "evict", doc: `in a citadel: evict who is staying in it`},
	{name: "jettison", doc: `dump the cargo`},
	// The StarDock and the computer.
	{name: "bank", params: []gameParam{opt("deposit", "amount"), opt("withdraw", "amount")},
		doc: `at the StarDock: the Galactic Bank, deposit or withdraw credits (or "all")`},
	{name: "underground_password", doc: `at the StarDock: buy the Underground's password from the Tavern's grimy trader (600-1,500 credits); .password is it, and the helper remembers it for this game, for underground_bounty`},
	{name: "underground_bounty", params: []gameParam{p("who", "str"), p("credits", "int"), opt("password", "str")},
		doc: `at the StarDock: enter the Underground and place a contract of credits on the trader who (a name: ask the player for it): alignment goes down 1 per 250 credits, .alignment the change (negative). password defaults to the one remembered (an error when none is: call underground_password first). .reason "refused": a wrong password (the helper forgets it; never try another guess, wrong tries escalate to a beating and death) or the trader is too good (alignment 200 or more is turned away); "no_target": no trader of that name; "credits"`},
	{name: "police_bounty", params: []gameParam{p("who", "str"), p("credits", "int")},
		doc: `at the StarDock: post a Federal reward of credits on who, a trader on the Ten Most Wanted List (a name: ask the player for it): alignment goes up 1 per 1,000 credits, .alignment the change. .reason "no_target" when who isn't listed (the error names who is), "credits"`},
	{name: "commission", doc: `at the StarDock: apply for a Federal commission (alignment 500 or more)`},
	{name: "buy_ship", params: []gameParam{p("ship", "str"), p("name", "str")},
		doc: `at the StarDock: trade in this ship for a class (its number or name, as a string) and name it`},
	{name: "mail", params: []gameParam{p("who", "str"), p("body", "str")}, doc: `send a trader a one-line message`},
	{name: "announce", params: []gameParam{p("body", "str")}, doc: `post a one-line announcement every trader reads`},
	{name: "avoid", params: []gameParam{opt("sector", "int"), opt("clear", "bool")},
		doc: `add a sector to the game's avoided sectors, or clear=True to avoid none`},
	{name: "port_report", params: []gameParam{p("sector", "int")}, doc: `the computer's report on a port you know (no turns): updates sector(n).port.stock`},
	{name: "warps", params: []gameParam{p("sector", "int")}, doc: `the computer's list of a sector's warps (no turns)`},
}

// gameBuiltins makes a builtin of each game action.
func gameBuiltins() map[string]builtinFn {
	out := map[string]builtinFn{}
	for _, ga := range gameActions {
		ga := ga
		out[ga.name] = act(func(h *helper, args starlark.Tuple, kw []starlark.Tuple) (*pending, error) {
			p, err := ga.build(args, kw)
			if err == nil && ga.name == "attack" {
				err = h.attackable(p.s.args["who"])
			}
			if err == nil && ga.name == "underground_bounty" {
				err = h.withPassword(p)
			}
			if err == nil && (ga.name == "steal" || ga.name == "rob") {
				if why := h.stealRefusal(); why != "" {
					p = &pending{settled: h.refusedBusted(ga.name, why)}
				}
			}
			return p, err
		})
	}
	return out
}

func (ga gameAction) build(args starlark.Tuple, kw []starlark.Tuple) (*pending, error) {
	if len(args) > len(ga.params) {
		return nil, fmt.Errorf("%s: at most %d arguments", ga.name, len(ga.params))
	}
	got := map[string]starlark.Value{}
	for i, v := range args {
		got[ga.params[i].name] = v
	}
	for _, kv := range kw {
		k, _ := starlark.AsString(kv[0])
		if !ga.has(k) {
			return nil, fmt.Errorf("%s: no argument %s", ga.name, k)
		}
		if _, dup := got[k]; dup {
			return nil, fmt.Errorf("%s: %s given twice", ga.name, k)
		}
		got[k] = kv[1]
	}
	a := map[string]any{}
	for _, gp := range ga.params {
		v, ok := got[gp.name]
		if !ok || v == starlark.None {
			if !gp.opt {
				return nil, fmt.Errorf("%s: %s is needed", ga.name, gp.name)
			}
			continue
		}
		x, err := gp.read(v)
		if err != nil {
			return nil, fmt.Errorf("%s: %s: %w", ga.name, gp.name, err)
		}
		a[gp.name] = x
	}
	return do(ga.name, a), nil
}

func (ga gameAction) has(name string) bool {
	for _, gp := range ga.params {
		if gp.name == name {
			return true
		}
	}
	return false
}

func (gp gameParam) read(v starlark.Value) (any, error) {
	switch gp.kind {
	case "int":
		n, err := starlark.AsInt32(v)
		if err != nil {
			return nil, fmt.Errorf("a whole number")
		}
		return n, nil
	case "bool":
		b, ok := v.(starlark.Bool)
		if !ok {
			return nil, fmt.Errorf("True or False")
		}
		return bool(b), nil
	case "amount":
		if s, ok := starlark.AsString(v); ok {
			return s, nil
		}
		n, err := starlark.AsInt32(v)
		if err != nil {
			return nil, fmt.Errorf(`a number or a word such as "max"`)
		}
		return n, nil
	}
	s, ok := starlark.AsString(v)
	if !ok {
		return nil, fmt.Errorf("a string")
	}
	return s, nil
}

// gameParams is each game action's parameters, for the lint.
func gameParams() map[string][]string {
	out := map[string][]string{}
	for _, ga := range gameActions {
		var ps []string
		for _, gp := range ga.params {
			n := gp.name
			if gp.opt {
				n += "?"
			}
			ps = append(ps, n)
		}
		out[ga.name] = ps
	}
	return out
}

// gameActionsDoc is ScriptAPI's section on the game actions.
func gameActionsDoc() string {
	var b strings.Builder
	b.WriteString("\nMore actions (each as the player would do it; returns like the actions above):\n")
	for _, ga := range gameActions { // the table's order: by topic
		var ps []string
		for _, gp := range ga.params {
			n := gp.name
			if gp.opt {
				n += "=None"
			}
			ps = append(ps, n)
		}
		fmt.Fprintf(&b, "  %s(%s)\n      %s\n", ga.name, strings.Join(ps, ", "), ga.doc)
	}
	return b.String()
}
