package assist

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/canonical/starlark/starlark"

	"github.com/mrdon/twvault/internal/events"
)

// Ship gear for scripts: what the ship carries (gear), buying it, and
// the Genesis torpedo and Atomic Detonator loop players call planet
// busting, the most tedious thing in the game to do by hand.
//
// The game shows gear only on the ship's info display (I, no turns),
// so genesis, destroy_planet and buy look again when they succeed:
// gear() is then current for a script's next check.

var gearQueries = map[string]builtinFn{
	"gear": noArgs("gear", gearValue),
	"experience": noArgs("experience", func(h *helper) starlark.Value {
		return optInt(h.self.Status.Experience)
	}),
	"stardock": stardockFn,
	"gear_shop": noArgs("gear_shop", func(h *helper) starlark.Value {
		if s, ok := h.nearestGearShop(); ok {
			return starlark.MakeInt(s)
		}
		return starlark.None
	}),
}

var gearActions = map[string]builtinFn{
	"info": act(func(h *helper, args starlark.Tuple, kw []starlark.Tuple) (*pending, error) {
		if err := starlark.UnpackArgs("info", args, kw); err != nil {
			return nil, err
		}
		return do("info", nil), nil
	}),
	"genesis": act(func(h *helper, args starlark.Tuple, kw []starlark.Tuple) (*pending, error) {
		var name string
		if err := starlark.UnpackArgs("genesis", args, kw, "name", &name); err != nil {
			return nil, err
		}
		name = strings.TrimSpace(name)
		switch {
		case name == "" || len(name) > 39 || strings.ContainsAny(name, "\r\n"):
			return nil, errors.New("genesis: name is one line, 1 to 39 characters")
		case slices.Contains(h.planetsHere(), name):
			return nil, fmt.Errorf("genesis: a planet named %q is already here; pick another name", name)
		}
		return withInfo(do("genesis", map[string]any{"name": name})), nil
	}),
	"destroy_planet": act(func(h *helper, args starlark.Tuple, kw []starlark.Tuple) (*pending, error) {
		if err := starlark.UnpackArgs("destroy_planet", args, kw); err != nil {
			return nil, err
		}
		if h.prompt != events.PromptPlanet {
			return nil, errors.New("destroy_planet: land on the planet first")
		}
		return withInfo(do("destroy_planet", nil)), nil
	}),
	"buy": buyFn,
}

// withInfo has p look at the ship's info once it succeeds, so gear()
// is current.
func withInfo(p *pending) *pending {
	p.then = step{"info", map[string]any{}}
	return p
}

// planetsHere are the names of the planets the player was shown in the
// ship's sector.
func (h *helper) planetsHere() []string {
	var out []string
	if v := h.sectorView(h.w.Here); v != nil {
		for _, p := range v.Planets {
			out = append(out, p.Name)
		}
	}
	return out
}

// gearValue is the ship's gear as its info display last showed it, None
// if never shown (info() shows it).
func gearValue(h *helper) starlark.Value {
	g := h.self.Status.Gear
	if g == nil {
		return starlark.None
	}
	return record(map[string]starlark.Value{
		"genesis_torpedoes": starlark.MakeInt(g.GenesisTorpedoes),
		"atomic_detonators": starlark.MakeInt(g.AtomicDetonators),
		"ether_probes":      starlark.MakeInt(g.EtherProbes),
		"mines":             starlark.MakeInt(g.Mines),
		"beacons":           starlark.MakeInt(g.Beacons),
		"corbomite":         starlark.MakeInt(g.Corbomite),
		"cloaks":            starlark.MakeInt(g.Cloaks),
		"mine_disruptors":   starlark.MakeInt(g.MineDisruptors),
		"scanner":           starlark.String(g.Scanner),
		"psychic_probe":     starlark.Bool(g.PsychicProbe),
		"planet_scanner":    starlark.Bool(g.PlanetScanner),
	})
}

// stardockFn is stardock(). Not known yet, it first asks the game: its
// info (V, no turns) names the StarDock's sector when the sysop allows.
// It asks once a call, and only from the command prompt.
func stardockFn(e *scriptErrand, args starlark.Tuple, kw []starlark.Tuple) (starlark.Value, error) {
	if err := starlark.UnpackArgs("stardock", args, kw); err != nil {
		return nil, err
	}
	ask := false
	known := func(h *helper) (starlark.Value, error) {
		if n := h.w.StarDock(); n != 0 {
			return starlark.MakeInt(n), nil
		}
		ask = !h.gameAsked && h.prompt == events.PromptCommand
		return starlark.None, nil
	}
	v, err := e.call(scriptReq{query: known})
	if err != nil || !ask {
		return v, err
	}
	if _, err := e.call(scriptReq{act: func(h *helper) (*pending, error) {
		h.gameAsked = true
		return do("game_status", nil), nil
	}}); err != nil {
		return nil, err
	}
	return e.call(scriptReq{query: known})
}

// buyFn is buy(items). One-of-a-kind gear the ship already has is left
// out (looking at the ship's info first if its gear isn't known); with
// nothing left it sends nothing and is ok, bought empty.
func buyFn(e *scriptErrand, args starlark.Tuple, kw []starlark.Tuple) (starlark.Value, error) {
	items, err := buyItems(args, kw)
	if err != nil {
		return nil, err
	}
	if slices.ContainsFunc(slices.Collect(maps.Keys(items)), func(it string) bool { return oneOff[it] }) {
		var unknown bool
		if _, err := e.call(scriptReq{query: func(h *helper) (starlark.Value, error) {
			unknown = h.self.Status.Gear == nil && h.prompt == events.PromptCommand
			return starlark.None, nil
		}}); err != nil {
			return nil, err
		}
		if unknown {
			if _, err := e.call(scriptReq{act: func(*helper) (*pending, error) { return do("info", nil), nil }}); err != nil {
				return nil, err
			}
		}
	}
	var had []string
	nothing, err := e.call(scriptReq{query: func(h *helper) (starlark.Value, error) {
		had = h.owned(items)
		if len(had) < len(items) {
			return nil, nil
		}
		here := h.w.Here
		return h.doneValue(&events.Done{Action: "buy", OK: true, Sector: &here}, nil), nil
	}})
	if err != nil {
		return nil, err
	}
	if len(had) > 0 {
		var words []string
		for _, it := range had {
			words = append(words, "a "+strings.ReplaceAll(it, "_", " "))
		}
		msg := "The ship already has " + strings.Join(words, " and ") + ": not buying it."
		if _, err := e.call(scriptReq{status: &msg}); err != nil {
			return nil, err
		}
	}
	if nothing != nil {
		return nothing, nil
	}
	for _, it := range had {
		delete(items, it)
	}
	return e.call(scriptReq{act: func(*helper) (*pending, error) {
		return withInfo(do("buy", map[string]any{"items": items})), nil
	}})
}

// oneOff are the items a ship takes one of (the Emporium installs them).
var oneOff = map[string]bool{"density_scanner": true, "holo_scanner": true, "planet_scanner": true, "psychic_probe": true}

// owned are the one-of-a-kind items asked for that the ship already
// has, sorted. A holo scanner does a
// density scanner's scans too.
func (h *helper) owned(items map[string]any) []string {
	g := h.self.Status.Gear
	var out []string
	for _, it := range slices.Sorted(maps.Keys(items)) {
		var has bool
		switch it {
		case "density_scanner":
			has = g != nil && g.Scanner != "" || h.hasScanner
		case "holo_scanner":
			has = g != nil && g.Scanner == "holo"
		case "planet_scanner":
			has = g != nil && g.PlanetScanner
		case "psychic_probe":
			has = g != nil && g.PsychicProbe
		}
		if has {
			out = append(out, it)
		}
	}
	return out
}

// buyItems reads buy's items: {item: count or "max"}.
func buyItems(args starlark.Tuple, kw []starlark.Tuple) (map[string]any, error) {
	var items *starlark.Dict
	if err := starlark.UnpackArgs("buy", args, kw, "items", &items); err != nil {
		return nil, err
	}
	m := map[string]any{}
	for _, kv := range items.Items() {
		item, ok := starlark.AsString(kv[0])
		if !ok || item == "" {
			return nil, fmt.Errorf("buy: item %s is not a name", kv[0])
		}
		if s, ok := starlark.AsString(kv[1]); ok && s == "max" {
			m[item] = "max"
			continue
		}
		n, err := starlark.AsInt32(kv[1])
		if err != nil {
			return nil, fmt.Errorf("buy: %s: a count or \"max\"", item)
		}
		if n < 1 {
			return nil, fmt.Errorf("buy: %s: a count of 1 or more", item)
		}
		m[item] = n
	}
	if len(m) == 0 {
		return nil, errors.New("buy: buy what?")
	}
	return m, nil
}
