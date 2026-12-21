package assist

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/canonical/starlark/starlark"
	"github.com/mrdon/twvault/twmp/internal/rivals/world"
)

// A script's view of the player's own planets: planets(), landed(), and
// the planet pick ("kind": "planet"). All of it comes from world.Estate,
// which holds only planets whose displays the player was shown as
// theirs (or their corporation's): fog of war holds.

// maxPlanetChoices is how many planets a pick lists, nearest first. A
// player may have hundreds: the rest stay choosable by typing (Ask.
// Search), so a View stays small.
const maxPlanetChoices = 30

// planetNone is an optional pick's answer for no planet.
const planetNone = "none"

func init() {
	queries["planets"] = noArgs("planets", func(h *helper) starlark.Value {
		pk := &picks{h: h}
		ps := pk.planets()
		out := make([]starlark.Value, len(ps))
		for i, p := range ps {
			out[i] = planetValue(h, p, pk.hops)
		}
		return starlark.NewList(out)
	})
}

// planetAsk reads a planet pick's own keys from its meta entry.
func planetAsk(d *starlark.Dict, a *ScriptAsk) error {
	for _, k := range []string{"choices", "default"} {
		if _, ok, _ := d.Get(starlark.String(k)); ok {
			return fmt.Errorf("Ask %s: a planet pick has no %s: it offers the player's planets.", a.ID, k)
		}
	}
	a.Default, a.Number = "", false
	if v, ok, _ := d.Get(starlark.String("citadel")); ok && v != starlark.None {
		n, err := starlark.AsInt32(v)
		if err != nil || n < 0 || n > 6 {
			return fmt.Errorf("Ask %s: citadel is a level, 0 to 6.", a.ID)
		}
		a.MinCitadel = n
	}
	if v, ok, _ := d.Get(starlark.String("optional")); ok {
		b, ok := v.(starlark.Bool)
		if !ok {
			return fmt.Errorf("Ask %s: optional is True or False.", a.ID)
		}
		a.Optional = bool(b)
	}
	return nil
}

// planetValue is one of the player's planets as a script sees it: its
// last display projected to today (world.Now: production, interest, a
// build finishing), with how far it is from here. hops may be nil.
func planetValue(h *helper, raw world.Planet, hops map[int]int) starlark.Value {
	p := h.w.Now(&raw)
	col, daily, amt := starlark.NewDict(3), starlark.NewDict(3), starlark.NewDict(3)
	for i, prod := range world.Products {
		col.SetKey(starlark.String(prod), starlark.MakeInt(p.Colonists[i]))
		daily.SetKey(starlark.String(prod), starlark.MakeInt(p.Daily[i]))
		amt.SetKey(starlark.String(prod), starlark.MakeInt(p.Amount[i]))
	}
	building := 0
	if p.BuildDays > 0 || p.Building != "" {
		building = p.Citadel + 1
	}
	age := 0
	if p.Seen != "" {
		age = max(0, h.w.Age(p.Seen))
	}
	r := map[string]starlark.Value{
		"name": starlark.String(p.Name), "number": starlark.MakeInt(p.Number),
		"sector": starlark.MakeInt(p.Sector), "class": starlark.String(p.Class), "kind": starlark.String(p.Class),
		"citadel": starlark.MakeInt(p.Citadel), "building": starlark.MakeInt(building),
		"build_days": starlark.MakeInt(p.BuildDays),
		"colonists":  col, "daily": daily, "amounts": amt,
		"fighters": starlark.MakeInt(p.Fighters), "treasury": starlark.MakeInt64(p.Treasury),
		"military": starlark.MakeInt(p.Military), "atmos": starlark.MakeInt(p.Atmos),
		"sect_lvl": starlark.MakeInt(p.SectLvl), "shields": starlark.MakeInt(p.Shields),
		"seen": starlark.String(p.Seen), "age": starlark.MakeInt(age),
		"hops": starlark.None, "here": starlark.Bool(p.Sector == h.w.Here && h.w.Here != 0),
		"robbed": starlark.None, "corp": starlark.Bool(p.Corp != 0), "key": starlark.String(planetKey(p)),
	}
	if p.Sector == h.w.Here && h.w.Here != 0 {
		r["hops"] = starlark.MakeInt(0)
	} else if n := hopsTo(hops, p.Sector); n != unreachable {
		r["hops"] = starlark.MakeInt(n)
	}
	if p.Robbed != "" {
		r["robbed"] = starlark.String(p.Robbed)
	}
	return record(r)
}

// planetKey names a planet across displays and calls: its sector and
// registry number, or for one made today (no number until landed on)
// its name.
func planetKey(p world.Planet) string {
	if p.Number > 0 {
		return fmt.Sprintf("%d:%d", p.Sector, p.Number)
	}
	return fmt.Sprintf("%d:new:%s", p.Sector, p.Name)
}

// planetLabel is a pick's line for a planet: the number tells apart
// two of the same name, or several in one sector.
func planetLabel(p world.Planet, hops map[int]int, here int) string {
	name := p.Name
	if p.Number > 0 {
		name += fmt.Sprintf(" #%d", p.Number)
	}
	parts := []string{fmt.Sprintf("sector %d", p.Sector)}
	if p.Citadel > 0 {
		parts = append(parts, fmt.Sprintf("Citadel %d", p.Citadel))
	}
	if p.Corp != 0 {
		parts = append(parts, "corp")
	}
	if p.Sector == here && here != 0 {
		parts = append(parts, "here")
	} else if n := hopsTo(hops, p.Sector); n != unreachable {
		parts = append(parts, plural(n, "hop"))
	}
	return name + " (" + strings.Join(parts, ", ") + ")"
}

// picks answers planet picks for one View or one run: the planets and
// the hops from here are found once (one search from here), however
// many asks and planets there are.
type picks struct {
	h    *helper
	done bool
	hops map[int]int    // from here: given, or found on first use
	ps   []world.Planet // projected to today, nearest first
}

func (k *picks) planets() []world.Planet {
	if !k.done {
		k.done = true
		if k.hops == nil {
			k.hops = k.h.hopsFrom(k.h.w.Here)
		}
		k.ps = k.h.planets(k.hops)
		for i := range k.ps {
			k.ps[i] = k.h.w.Now(&k.ps[i])
		}
	}
	return k.ps
}

// fits are the planets a pick offers: those with its citadel.
func (k *picks) fits(a ScriptAsk) []world.Planet {
	ps := k.planets()
	if a.MinCitadel == 0 {
		return ps
	}
	return slices.DeleteFunc(slices.Clone(ps), func(p world.Planet) bool { return p.Citadel < a.MinCitadel })
}

// offer is a script's ask as put to the player now: a planet pick's
// choices are the nearest of the player's planets, its default the
// last one picked while it is still there, else the nearest.
func (k *picks) offer(sc *Script, a ScriptAsk) Ask {
	h := k.h
	if a.Kind != askPlanet {
		def := h.askDefault(sc, a)
		if len(a.Choices) > 0 && !slices.ContainsFunc(a.Choices, func(c string) bool { return strings.EqualFold(c, def) }) {
			def = a.Default // remembered from before the script's choices changed
		}
		return Ask{Prompt: a.Prompt, Default: def, Choices: a.Choices}
	}
	fits := k.fits(a)
	q := Ask{Prompt: a.Prompt, More: "Your planets the helper has seen, nearest first."}
	def := h.askDefault(sc, a)
	at := slices.IndexFunc(fits, func(p world.Planet) bool { return planetKey(p) == def })
	switch {
	case def == planetNone && a.Optional:
	case at >= 0:
	case len(fits) > 0:
		def, at = planetKey(fits[0]), 0
	case a.Optional:
		def = planetNone
	default:
		def = ""
	}
	q.Default = def
	for i, p := range fits {
		if i < maxPlanetChoices || i == at {
			q.Choices = append(q.Choices, planetKey(p))
			q.Labels = append(q.Labels, planetLabel(p, k.hops, h.w.Here))
		}
	}
	if len(fits) > maxPlanetChoices {
		q.Search = true
		q.More = fmt.Sprintf("The nearest %d of your %d planets; type a name, #number or sector for another.", maxPlanetChoices, len(fits))
	}
	if a.Optional {
		q.Choices, q.Labels = append(q.Choices, planetNone), append(q.Labels, "None")
	}
	return q
}

// lacking says why a script can't run for want of a planet to pick
// ("" when it can): the Detail of its item.
func (k *picks) lacking(sc *Script) string {
	for _, a := range sc.Asks {
		if a.Kind == askPlanet && !a.Optional && len(k.fits(a)) == 0 {
			if a.MinCitadel > 0 && len(k.planets()) > 0 {
				return fmt.Sprintf("no planet with Citadel %d+", a.MinCitadel)
			}
			return "no planets known"
		}
	}
	return ""
}

// pick reads a planet pick's answer (a choice's key, or what the player
// typed) into the planet's record, fresh now, and the key to remember.
func (k *picks) pick(a ScriptAsk, s string) (starlark.Value, string, error) {
	s = strings.TrimSpace(s)
	if a.Optional && strings.EqualFold(s, planetNone) {
		return starlark.None, planetNone, nil
	}
	fits := k.fits(a)
	if s == "" {
		if len(fits) == 0 {
			return nil, "", fmt.Errorf("%s: %s: land on one of your planets first.", a.Prompt, k.lacking(&Script{Asks: []ScriptAsk{a}}))
		}
		s = planetKey(fits[0])
	}
	if p, ok := findPlanet(fits, s, k.hops, k.h.w.Here); ok {
		return planetValue(k.h, p, k.hops), planetKey(p), nil
	}
	if p, ok := findPlanet(k.planets(), s, k.hops, k.h.w.Here); ok {
		return nil, "", fmt.Errorf("%s: %s has no citadel of level %d.", a.Prompt, p.Name, a.MinCitadel)
	}
	return nil, "", fmt.Errorf("%s: none of your planets is %q (land on one to add it).", a.Prompt, s)
}

// findPlanet finds what a player answered among ps (nearest first): a
// key, a label, a name, "#12" (its number), a sector's number (its
// nearest planet there), or failing those, the one label holding s.
func findPlanet(ps []world.Planet, s string, hops map[int]int, here int) (world.Planet, bool) {
	tests := []func(p world.Planet) bool{
		func(p world.Planet) bool { return planetKey(p) == s },
		func(p world.Planet) bool { return strings.EqualFold(planetLabel(p, hops, here), s) },
		func(p world.Planet) bool { return strings.EqualFold(p.Name, s) },
	}
	if n, err := strconv.Atoi(strings.TrimPrefix(s, "#")); err == nil {
		if strings.HasPrefix(s, "#") {
			tests = append(tests, func(p world.Planet) bool { return p.Number == n })
		} else {
			tests = append(tests, func(p world.Planet) bool { return p.Sector == n })
		}
	}
	for _, t := range tests {
		if i := slices.IndexFunc(ps, t); i >= 0 {
			return ps[i], true
		}
	}
	low := strings.ToLower(s)
	var found []world.Planet
	for _, p := range ps {
		if strings.Contains(strings.ToLower(planetLabel(p, hops, here)), low) {
			found = append(found, p)
		}
	}
	if len(found) == 1 {
		return found[0], true
	}
	return world.Planet{}, false
}
