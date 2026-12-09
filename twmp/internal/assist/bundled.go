package assist

import (
	"embed"
	"fmt"
	"path"
	"slices"
	"strings"
	"sync"

	"github.com/canonical/starlark/starlark"
)

// The helper's own actions are scripts too, shipped with the server
// (bundled/*.star), so the player can read exactly what each does. The
// menu still builds their items (keys, computed defaults, remembered
// answers) and checks the answers; the action then runs its bundled
// script. Most are one call to the library errand that does the work;
// Smart move is written out in full with the primitives.

//go:embed bundled/*.star
var bundledFS embed.FS

// bundledPrefix starts a bundled script's ID.
const bundledPrefix = "builtin:"

var bundledScripts = sync.OnceValue(func() []*Script {
	files, err := bundledFS.ReadDir("bundled")
	if err != nil {
		panic(err)
	}
	var out []*Script
	for _, f := range files {
		src, err := bundledFS.ReadFile(path.Join("bundled", f.Name()))
		if err != nil {
			panic(err)
		}
		sc, err := ParseScript(string(src))
		if err != nil {
			panic(fmt.Sprintf("bundled %s: %v", f.Name(), err))
		}
		sc.ID, sc.Builtin = bundledPrefix+strings.TrimSuffix(f.Name(), ".star"), true
		out = append(out, sc)
	}
	slices.SortFunc(out, func(a, b *Script) int { return strings.Compare(a.Name, b.Name) })
	return out
})

// Bundled is the helper's own scripts, read-only, by name.
func Bundled() []*Script { return bundledScripts() }

// BundledScript is one of the helper's own scripts by file name
// ("smart_move"), nil if none.
func BundledScript(name string) *Script {
	for _, sc := range bundledScripts() {
		if sc.ID == bundledPrefix+name {
			return sc
		}
	}
	return nil
}

// File is a bundled script's name ("smart_move"), for BundledScript.
func (sc *Script) File() string { return strings.TrimPrefix(sc.ID, bundledPrefix) }

// bundled is an errand that runs a bundled script with args as main's
// answers. prepared, if set, is the errand the menu already built and
// checked from the same answers: the script's library call of that
// name runs it rather than building it again. label is what the
// errand is called while it runs.
func bundled(name, label string, args map[string]any, prepared errand, preparedFor string) *scriptErrand {
	sc := BundledScript(name)
	if sc == nil {
		panic("no bundled script " + name)
	}
	d := starlark.NewDict(len(args))
	for k, v := range args {
		var sv starlark.Value
		switch v := v.(type) {
		case int:
			sv = starlark.MakeInt(v)
		case string:
			sv = starlark.String(v)
		case bool:
			sv = starlark.Bool(v)
		case nil:
			sv = starlark.None
		default:
			panic(fmt.Sprintf("bundled %s: arg %s: %T", name, k, v))
		}
		d.SetKey(starlark.String(k), sv)
	}
	e := newScriptErrand(sc, d)
	e.name, e.prepared, e.preparedFor = label, prepared, preparedFor
	return e
}

// bundledFor runs a menu-built errand through its bundled script.
func bundledFor(kind, label string, e errand) errand {
	switch x := e.(type) {
	case *pairTrade:
		return bundled("pair", label, map[string]any{"buy": x.p.Buy, "sell": x.p.Sell,
			"rounds": x.rounds, "stop_at": x.stopAt}, e, "pair")
	case *explore:
		return bundled("explore", label, map[string]any{"sectors": x.want, "blind": x.blind}, e, "explore")
	case *goTo:
		return bundled("goto", label, map[string]any{"to": x.to}, e, "goto")
	case *colonize:
		return bundled("colonize", label, map[string]any{"sector": x.sector, "planet": x.number,
			"name": x.name, "trips": x.trips, "work_on": x.group}, e, "colonize")
	case *tradeHere:
		if kind == "tradeto" {
			return bundled("trade_to", label, map[string]any{"to": x.then}, e, "trade_to")
		}
		buy := x.buy
		if buy == "" {
			buy = nothing
		}
		return bundled("trade", label, map[string]any{"buy": buy}, e, "trade_here")
	case *probe:
		var to any
		if x.to != 0 {
			to = x.to
		}
		return bundled("probe", label, map[string]any{"probes": x.want, "to": to}, e, "send_probes")
	}
	return e
}
