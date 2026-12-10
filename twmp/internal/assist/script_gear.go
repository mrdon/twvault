package assist

import (
	"errors"
	"fmt"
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
//
// A script may blow up only a planet its own run made: one it landed on
// by name could otherwise be an older planet of the player's of that
// name.

// madePlanet is a planet a script's run made with a Genesis torpedo.
type madePlanet struct {
	sector int
	name   string
}

var gearQueries = map[string]builtinFn{
	"gear": noArgs("gear", gearValue),
	"experience": noArgs("experience", func(h *helper) starlark.Value {
		return optInt(h.self.Status.Experience)
	}),
	"stardock": noArgs("stardock", func(h *helper) starlark.Value {
		if n := h.w.StarDock(); n != 0 {
			return starlark.MakeInt(n)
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
		here := h.w.Here
		p := withInfo(do("genesis", map[string]any{"name": name}))
		p.onOK = func(h *helper, e *scriptErrand) {
			e.made = append(e.made, madePlanet{sector: here, name: name})
		}
		return p, nil
	}),
	"destroy_planet": act(func(h *helper, args starlark.Tuple, kw []starlark.Tuple) (*pending, error) {
		if err := starlark.UnpackArgs("destroy_planet", args, kw); err != nil {
			return nil, err
		}
		e, _ := h.errand.(*scriptErrand)
		p := h.w.Landed()
		if e == nil || p == nil || h.prompt != events.PromptPlanet {
			return nil, errors.New("destroy_planet: land on the planet first")
		}
		if !slices.Contains(e.made, madePlanet{sector: p.Sector, name: p.Name}) {
			return nil, errors.New("destroy_planet: only a planet this run made with genesis()")
		}
		return withInfo(do("destroy_planet", nil)), nil
	}),
	"buy": act(func(h *helper, args starlark.Tuple, kw []starlark.Tuple) (*pending, error) {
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
		return withInfo(do("buy", map[string]any{"items": m})), nil
	}),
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
