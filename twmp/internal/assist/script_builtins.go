package assist

import (
	"errors"
	"fmt"
	"slices"
	"sync"

	"github.com/canonical/starlark/starlark"
	"github.com/canonical/starlark/starlarkstruct"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/world"
)

// The builtins are the whole of a script's world (ScriptAPI documents
// them). Queries read only the player's own notebook. Actions are the
// game's named actions (docs/events.md): a script can do anything the
// player can (script_actions.go has the rest).

// scriptSafety is what a run demands of every function it calls, and
// what the builtins declare: bounded steps and memory (the thread
// counts both), no clock, no I/O. Universe functions that can't promise
// it are refused at the call.
const scriptSafety = starlark.CPUSafe | starlark.MemSafe | starlark.TimeSafe | starlark.IOSafe

type builtinFn func(e *scriptErrand, args starlark.Tuple, kw []starlark.Tuple) (starlark.Value, error)

var builtins = sync.OnceValue(func() starlark.StringDict {
	d := starlark.StringDict{}
	add := func(name string, fn builtinFn) {
		d[name] = starlark.NewBuiltinWithSafety(name, scriptSafety, func(th *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kw []starlark.Tuple) (starlark.Value, error) {
			e, _ := th.Local(runKey).(*scriptErrand)
			if e == nil {
				return nil, fmt.Errorf("%s: only inside main", name)
			}
			v, err := fn(e, args, kw)
			if err == nil && v != nil {
				// What a builtin hands back counts against the run's
				// memory too: a script could keep every answer. Twice:
				// building it (a Go map per record) allocates about as
				// much again, which the process pays for as well.
				err = th.AddAllocs(starlark.SafeMul(2, starlark.EstimateSize(v)))
			}
			return v, err
		})
	}
	for name, q := range queries {
		add(name, q)
	}
	for name, a := range actions {
		add(name, a)
	}
	for name, l := range libraries {
		add(name, l)
	}
	for name, q := range gearQueries {
		add(name, q)
	}
	for name, q := range shipQueries {
		add(name, q)
	}
	for name, a := range gearActions {
		add(name, a)
	}
	for name, a := range gameBuiltins() {
		add(name, a)
	}
	add("to_command", toCommand)
	add("status", func(e *scriptErrand, args starlark.Tuple, kw []starlark.Tuple) (starlark.Value, error) {
		var text string
		if err := starlark.UnpackArgs("status", args, kw, "text", &text); err != nil {
			return nil, err
		}
		return e.call(scriptReq{status: &text})
	})
	add("stop", func(e *scriptErrand, args starlark.Tuple, kw []starlark.Tuple) (starlark.Value, error) {
		note, kind := "Stopped.", NoteDone
		if err := starlark.UnpackArgs("stop", args, kw, "note?", &note, "kind?", &kind); err != nil {
			return nil, err
		}
		if !slices.Contains([]string{NoteDone, NoteStopped, NoteFailed}, kind) {
			return nil, errors.New("stop: kind is done, stopped or failed")
		}
		return nil, stopNote{note, kind}
	})
	return d
})

// query makes a builtin answered on the helper's goroutine.
func query(fn func(h *helper, args starlark.Tuple, kw []starlark.Tuple) (starlark.Value, error)) builtinFn {
	return func(e *scriptErrand, args starlark.Tuple, kw []starlark.Tuple) (starlark.Value, error) {
		return e.call(scriptReq{query: func(h *helper) (starlark.Value, error) { return fn(h, args, kw) }})
	}
}

// noArgs is a query of no arguments.
func noArgs(name string, fn func(h *helper) starlark.Value) builtinFn {
	return query(func(h *helper, args starlark.Tuple, kw []starlark.Tuple) (starlark.Value, error) {
		if err := starlark.UnpackArgs(name, args, kw); err != nil {
			return nil, err
		}
		return fn(h), nil
	})
}

var queries = map[string]builtinFn{
	"here":    noArgs("here", func(h *helper) starlark.Value { return starlark.MakeInt(h.w.Here) }),
	"turns":   noArgs("turns", func(h *helper) starlark.Value { return starlark.MakeInt(h.w.Turns()) }),
	"credits": noArgs("credits", func(h *helper) starlark.Value { return starlark.MakeInt64(h.w.Credits()) }),
	"probes":  noArgs("probes", func(h *helper) starlark.Value { return starlark.MakeInt(max(h.probesAboard(), 0)) }),
	"prompt":  noArgs("prompt", func(h *helper) starlark.Value { return starlark.String(h.prompt) }),
	"scanner": noArgs("scanner", func(h *helper) starlark.Value {
		if !h.gearKnown() {
			return starlark.None // not known yet: a density scan finds out
		}
		return starlark.String(h.scanner())
	}),
	"holds":  noArgs("holds", holdsValue),
	"landed": noArgs("landed", landedValue),
	"nearest_unexplored": noArgs("nearest_unexplored", func(h *helper) starlark.Value {
		if h.dry != nil && h.dry.fog.lost {
			return starlark.MakeInt(h.dry.fog.next()) // a placeholder (dryrun_fog.go)
		}
		if p := h.unexplored(); p != nil {
			return starlark.MakeInt(p[len(p)-1])
		}
		return starlark.None
	}),
	"sector": query(func(h *helper, args starlark.Tuple, kw []starlark.Tuple) (starlark.Value, error) {
		var n int
		if err := starlark.UnpackArgs("sector", args, kw, "n", &n); err != nil {
			return nil, err
		}
		return sectorValue(h, n), nil
	}),
	"path_to": query(func(h *helper, args starlark.Tuple, kw []starlark.Tuple) (starlark.Value, error) {
		var n int
		var ts starlark.Value = starlark.False
		if err := starlark.UnpackArgs("path_to", args, kw, "n", &n, "through_suspects?", &ts); err != nil {
			return nil, err
		}
		through, err := passing("path_to", ts)
		if err != nil {
			return nil, err
		}
		r := h.route(h.w.Here, n)
		if through != nil {
			r = h.routeThrough(h.w.Here, n, through)
		}
		if r != nil {
			return ints(r), nil
		}
		return starlark.None, nil
	}),
	"pairs": query(func(h *helper, args starlark.Tuple, kw []starlark.Tuple) (starlark.Value, error) {
		unsure := false
		if err := starlark.UnpackArgs("pairs", args, kw, "include_unsure?", &unsure); err != nil {
			return nil, err
		}
		hops := h.hopsFrom(h.w.Here)
		var out []starlark.Value
		for _, p := range h.knownPairs(hops) {
			if p.Unsure && !unsure {
				continue
			}
			n := min(hopsTo(hops, p.Buy), hopsTo(hops, p.Sell))
			var hv starlark.Value = starlark.None
			if n != unreachable {
				hv = starlark.MakeInt(n)
			}
			out = append(out, record(map[string]starlark.Value{"buy": starlark.MakeInt(p.Buy),
				"sell": starlark.MakeInt(p.Sell), "product": starlark.String(p.Product),
				"back": starlark.String(p.Back), "unsure": starlark.Bool(p.Unsure), "hops": hv,
				"low": starlark.String(h.pairLow(p, h.nb.stopAt()))}))
		}
		if p, ok := h.dryPair(); ok && len(out) == 0 {
			out = append(out, pairsValue(p))
		}
		return starlark.NewList(out), nil
	}),
}

func holdsValue(h *helper) starlark.Value {
	s := h.self.Status
	r := map[string]starlark.Value{"total": optInt(s.Holds), "empty": optInt(s.HoldsEmpty),
		"colonists": optInt(s.Colonists)}
	for _, p := range world.Products {
		r[p] = starlark.None
	}
	if c := s.Cargo; c != nil {
		r["fuel_ore"], r["organics"], r["equipment"] = starlark.MakeInt(c.FuelOre), starlark.MakeInt(c.Organics), starlark.MakeInt(c.Equipment)
	}
	return record(r)
}

// sectorValue is what the player knows of a sector: shown up close
// (seen), by a scan, or not at all.
func sectorValue(h *helper, n int) starlark.Value {
	r := map[string]starlark.Value{"number": starlark.MakeInt(n), "seen": starlark.Bool(h.w.Seen(n)),
		"warps": ints(warpsOf(h.w, n)), "port": starlark.None, "planets": starlark.NewList(nil),
		"hazard": starlark.Bool(h.unsafe(n)), "hops": starlark.None, "suspect": starlark.None,
		"fedspace": starlark.Bool(h.fedSpace(n)), "density": starlark.None}
	if d, ok := h.densities[n]; ok {
		r["density"] = starlark.MakeInt(d)
	}
	r["age"] = starlark.None
	if a, ok := h.shownAge(n); ok {
		r["age"] = starlark.MakeInt(a)
	}
	if h.suspected(n) {
		r["suspect"] = starlark.String(odd(h, n))
	}
	if n == h.w.StarDock() && n != 0 {
		r["stardock"] = starlark.True
	} else {
		r["stardock"] = starlark.False
	}
	if hops, ok := h.hopsFrom(h.w.Here)[n]; ok {
		r["hops"] = starlark.MakeInt(hops)
	}
	sectorShips(r, h.shipsView(n))
	if v := h.shipsView(n); v != nil { // this call's display first, as for ships
		if p := v.Port; p != nil && !v.PortDestroyed {
			r["port"] = portValue(h, n, p.Name, p.Class, p.Trade)
		}
		var ps []starlark.Value
		for _, p := range v.Planets {
			ps = append(ps, starlark.String(p.Name))
		}
		r["planets"] = starlark.NewList(ps)
	} else if p := h.w.Ports[n]; p != nil {
		r["port"] = portValue(h, n, p.Name, p.Class, p.Trade)
	}
	return record(r)
}

// portValue is a port as the player knows it, with .stock: each
// product's .amount and .percent as last shown (less what was traded
// since, regrown a day at a time; stock.go), None if never shown.
func portValue(h *helper, n int, name string, class int, trade string) starlark.Value {
	stock := map[string]starlark.Value{}
	for _, prod := range world.Products {
		stock[prod] = starlark.None
		if st := h.w.Stock(n, prod); st.Known {
			stock[prod] = record(map[string]starlark.Value{"amount": starlark.MakeInt(st.Amount),
				"percent": starlark.MakeInt(st.Percent)})
		}
	}
	// "class" is reserved in Starlark (p.class won't parse): .kind is
	// the same number. .shop: it sells holds, fighters and shields.
	return record(map[string]starlark.Value{"name": starlark.String(name), "class": starlark.MakeInt(class),
		"kind": starlark.MakeInt(class), "shop": starlark.Bool(class == 0 || class == 9),
		"trade": starlark.String(trade), "stock": record(stock), "busted": starlark.Bool(h.w.Busted[n]),
		"last_steal": starlark.Bool(n != 0 && h.nb.LastSteal == n)})
}

// landedValue is the player's own planet the ship is landed on, as
// planets() gives it; None elsewhere (or on someone else's).
func landedValue(h *helper) starlark.Value {
	p := h.w.Landed()
	if p == nil || h.prompt != events.PromptPlanet {
		return starlark.None
	}
	return planetValue(h, *p, nil)
}

// act makes an action builtin: build reads its arguments into the step
// on the helper's goroutine.
func act(build func(h *helper, args starlark.Tuple, kw []starlark.Tuple) (*pending, error)) builtinFn {
	return func(e *scriptErrand, args starlark.Tuple, kw []starlark.Tuple) (starlark.Value, error) {
		return e.call(scriptReq{act: func(h *helper) (*pending, error) { return build(h, args, kw) }})
	}
}

// do is a step of a named action with no arguments to check.
func do(action string, args map[string]any) *pending {
	if args == nil {
		args = map[string]any{}
	}
	return &pending{s: step{action, args}}
}

var actions = map[string]builtinFn{
	"move": act(func(h *helper, args starlark.Tuple, kw []starlark.Tuple) (*pending, error) {
		var n int
		var ts starlark.Value = starlark.False
		if err := starlark.UnpackArgs("move", args, kw, "n", &n, "through_suspects?", &ts); err != nil {
			return nil, err
		}
		through, err := passing("move", ts)
		if err != nil {
			return nil, err
		}
		if _, err := h.sector(fmt.Sprint(n)); err != nil {
			return nil, fmt.Errorf("move: no sector %d", n)
		}
		if h.hazard(n) {
			return nil, errors.New("move: " + h.keepOut(n))
		}
		return &pending{move: true, to: n, through: through}, nil
	}),
	"trade": act(func(h *helper, args starlark.Tuple, kw []starlark.Tuple) (*pending, error) {
		var buy, sell starlark.Value = starlark.None, starlark.None
		var haggle string
		if err := starlark.UnpackArgs("trade", args, kw, "buy?", &buy, "sell?", &sell, "haggle?", &haggle); err != nil {
			return nil, err
		}
		b, err := goods("trade", buy, "max")
		if err != nil {
			return nil, err
		}
		s, err := goods("trade", sell, "all")
		if err != nil {
			return nil, err
		}
		switch haggle {
		case "":
			haggle = h.nb.haggleMode()
		case haggleQuick:
			haggle = "none"
		case haggleBest:
			haggle = haggleExact
		case "good", "auto", "hard", "none":
		default:
			return nil, errors.New("trade: haggle is best, good, quick, auto, hard or none")
		}
		if refusable(haggle) && h.bestRefused {
			haggle = "auto"
		}
		return do("trade", map[string]any{"buy": b, "sell": s, "haggle": haggle}), nil
	}),
	"scan": act(func(h *helper, args starlark.Tuple, kw []starlark.Tuple) (*pending, error) {
		kind := "density"
		if err := starlark.UnpackArgs("scan", args, kw, "kind?", &kind); err != nil {
			return nil, err
		}
		if kind != "density" && kind != "holo" {
			return nil, errors.New("scan: kind is density or holo")
		}
		return do("scan", map[string]any{"kind": kind}), nil
	}),
	"plot": act(func(h *helper, args starlark.Tuple, kw []starlark.Tuple) (*pending, error) {
		var to int
		if err := starlark.UnpackArgs("plot", args, kw, "to", &to); err != nil {
			return nil, err
		}
		return do("plot", map[string]any{"to": to}), nil
	}),
	"probe": act(func(h *helper, args starlark.Tuple, kw []starlark.Tuple) (*pending, error) {
		var n int
		if err := starlark.UnpackArgs("probe", args, kw, "n", &n); err != nil {
			return nil, err
		}
		return do("probe", map[string]any{"sector": n}), nil
	}),
	"land": act(func(h *helper, args starlark.Tuple, kw []starlark.Tuple) (*pending, error) {
		var number int
		var name string
		if err := starlark.UnpackArgs("land", args, kw, "planet?", &number, "name?", &name); err != nil {
			return nil, err
		}
		a := map[string]any{}
		if number > 0 {
			a["planet"] = number
		}
		if name != "" {
			a["name"] = name
		}
		return do("land", a), nil
	}),
	"planet": act(func(h *helper, args starlark.Tuple, kw []starlark.Tuple) (*pending, error) {
		var take, leave starlark.Value = starlark.None, starlark.None
		if err := starlark.UnpackArgs("planet", args, kw, "take?", &take, "leave?", &leave); err != nil {
			return nil, err
		}
		a := map[string]any{}
		for _, side := range []struct {
			name string
			v    starlark.Value
		}{{"take", take}, {"leave", leave}} {
			if side.v == starlark.None {
				continue
			}
			m, err := planetGoods(side.v)
			if err != nil {
				return nil, fmt.Errorf("planet: %s: %w", side.name, err)
			}
			a[side.name] = m
		}
		if len(a) == 0 {
			return nil, errors.New("planet: take or leave what?")
		}
		return do("planet", a), nil
	}),
	"liftoff": act(func(h *helper, args starlark.Tuple, kw []starlark.Tuple) (*pending, error) {
		if err := starlark.UnpackArgs("liftoff", args, kw); err != nil {
			return nil, err
		}
		return do("liftoff", nil), nil
	}),
}

// goods reads a trade's buy or sell: a product, a list of them (each
// all it can: whole), or a dict of product to an amount or whole.
func goods(fn string, v starlark.Value, whole string) (map[string]any, error) {
	out := map[string]any{}
	if v == starlark.None {
		return out, nil
	}
	put := func(p starlark.Value, amt any) error {
		s, ok := starlark.AsString(p)
		name, known := groupOf(s)
		if !ok || !known {
			return fmt.Errorf("%s: no product %s (fuel_ore, organics or equipment)", fn, p)
		}
		out[name] = amt
		return nil
	}
	switch v := v.(type) {
	case starlark.String:
		return out, put(v, whole)
	case *starlark.Dict:
		for _, it := range v.Items() {
			amt, err := amount(it[1], whole)
			if err != nil {
				return nil, fmt.Errorf("%s: %s: %w", fn, it[0], err)
			}
			if err := put(it[0], amt); err != nil {
				return nil, err
			}
		}
		return out, nil
	}
	if xs := iterable(v); xs != nil {
		for _, x := range xs {
			if err := put(x, whole); err != nil {
				return nil, err
			}
		}
		return out, nil
	}
	return nil, fmt.Errorf("%s: a product, a list of them or a dict", fn)
}

// amount is a count, or the word for as many as can be: whole, or
// the word given when whole is "".
func amount(v starlark.Value, whole string) (any, error) {
	if s, ok := starlark.AsString(v); ok {
		if s == "max" || s == "all" {
			if whole == "" {
				return s, nil
			}
			return whole, nil
		}
		return nil, fmt.Errorf("%q is not a number, max or all", s)
	}
	n, err := starlark.AsInt32(v)
	if err != nil || n < 0 {
		return nil, errors.New("a count of 0 or more")
	}
	return n, nil
}

// planetGoods reads planet()'s take or leave: {good: amount}, with
// colonists on a planet by production ({"colonists": {"organics": 10}}).
func planetGoods(v starlark.Value) (map[string]any, error) {
	d, ok := v.(*starlark.Dict)
	if !ok {
		return nil, errors.New("a dict of good to amount")
	}
	out := map[string]any{}
	for _, it := range d.Items() {
		k, _ := starlark.AsString(it[0])
		if !slices.Contains([]string{"fuel_ore", "organics", "equipment", "fighters", "colonists"}, k) {
			return nil, fmt.Errorf("no good %s", it[0])
		}
		if sub, ok := it[1].(*starlark.Dict); ok && k == "colonists" {
			m := map[string]any{}
			for _, g := range sub.Items() {
				name, _ := starlark.AsString(g[0])
				if !slices.Contains(world.Products, name) {
					return nil, fmt.Errorf("colonists: no production %s", g[0])
				}
				a, err := amount(g[1], "")
				if err != nil {
					return nil, err
				}
				m[name] = a
			}
			out[k] = m
			continue
		}
		a, err := amount(it[1], "")
		if err != nil {
			return nil, fmt.Errorf("%s: %w", k, err)
		}
		out[k] = a
	}
	return out, nil
}

func record(m map[string]starlark.Value) starlark.Value {
	return starlarkstruct.FromStringDict(starlark.String("result"), m)
}

func optInt(p *int) starlark.Value {
	if p == nil {
		return starlark.None
	}
	return starlark.MakeInt(*p)
}

func ints(xs []int) *starlark.List {
	out := make([]starlark.Value, len(xs))
	for i, x := range xs {
		out[i] = starlark.MakeInt(x)
	}
	return starlark.NewList(out)
}

// passing reads through_suspects: True lets every suspect by, a list
// of sectors only those (a colonist run's own ends, say: a sector
// whose density the player knows the reason for); False or [] none.
func passing(fn string, v starlark.Value) (func(int) bool, error) {
	switch v := v.(type) {
	case starlark.Bool:
		if v {
			return func(int) bool { return true }, nil
		}
		return nil, nil
	case *starlark.List, starlark.Tuple:
		set := map[int]bool{}
		it := starlark.Iterate(v)
		defer it.Done()
		var x starlark.Value
		for it.Next(&x) {
			n, err := starlark.AsInt32(x)
			if err != nil {
				return nil, fmt.Errorf("%s: through_suspects: %s is not a sector", fn, x)
			}
			set[n] = true
		}
		if len(set) == 0 {
			return nil, nil
		}
		return func(s int) bool { return set[s] }, nil
	}
	return nil, fmt.Errorf("%s: through_suspects: True, False or a list of sectors, not %s", fn, v.Type())
}
