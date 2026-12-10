package assist

import (
	"github.com/canonical/starlark/starlark"

	"github.com/mrdon/twvault/internal/events"
)

// The ship's fighting state, for scripts: the player's own status as
// the game last showed it, and what a sector display showed of who
// else is there. Fog of war: nothing the player wasn't shown.

var shipQueries = map[string]builtinFn{
	"alignment": noArgs("alignment", func(h *helper) starlark.Value { return optInt(h.self.Status.Alignment) }),
	"fighters":  noArgs("fighters", func(h *helper) starlark.Value { return optInt(h.self.Status.Fighters) }),
	"shields":   noArgs("shields", func(h *helper) starlark.Value { return optInt(h.self.Status.Shields) }),
	"ship":      noArgs("ship", shipValue),
}

// deployedValue is fighters or mines a sector display showed, None for
// none shown.
func deployedValue(d *events.Deployed) starlark.Value {
	if d == nil {
		return starlark.None
	}
	return record(map[string]starlark.Value{"count": starlark.MakeInt(d.Count),
		"owner": starlark.String(d.Owner), "mode": starlark.String(d.Mode)})
}

// tradersValue is the ships a sector display showed, the player's own
// not among them: the trader's whole name (what attack's who takes),
// kind ("" a player, "ferrengi", "alien", "federal"), ship type and
// fighters when shown (else None).
func tradersValue(ts []events.Trader) starlark.Tuple {
	if len(ts) == 0 {
		return nil // an empty tuple: allocates nothing, on every sector() call
	}
	out := make(starlark.Tuple, 0, len(ts))
	for _, t := range ts {
		out = append(out, record(map[string]starlark.Value{"name": starlark.String(t.Name),
			"kind": starlark.String(t.Kind), "ship_type": starlark.String(t.ShipType),
			"fighters": optInt(t.Fighters)}))
	}
	return out
}

// sectorShips adds what a display showed of a sector's fighters, mines
// and ships to its record.
func sectorShips(r map[string]starlark.Value, v *events.SectorView) {
	r["fighters"], r["mines"], r["traders"] = starlark.None, starlark.None, starlark.Tuple(nil)
	if v == nil {
		return
	}
	r["fighters"], r["mines"], r["traders"] = deployedValue(v.Fighters), deployedValue(v.Mines), tradersValue(v.Traders)
}
