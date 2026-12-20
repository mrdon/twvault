package assist

import (
	"encoding/json"
	"slices"
	"strings"

	"github.com/canonical/starlark/starlark"

	"github.com/mrdon/twvault/internal/events"
)

// What a fighting script needs to see: who is in a sector as the
// latest display of it showed (a holo scan of a sector seen before
// included, so a ship that fled next door can be found), who left the
// player's sector, and how each attack went. All of it is what the
// player was shown.

// ships keeps the latest view of each sector with ships in it: the
// sector display, or a holo scan's or a probe's sighting, whichever
// came last. The notebook's sector record keeps the up-close display,
// which a scan doesn't replace.
type ships map[int]*events.SectorView

// sawShips notes the views an event carries, and ships that left.
func (h *helper) sawShips(typ string, line []byte) {
	if h.views == nil {
		h.views = ships{}
	}
	switch typ {
	case events.TypeSector:
		var s events.Sector
		if json.Unmarshal(line, &s) == nil && s.Sector != 0 {
			h.views[s.Sector] = &s.SectorView
			h.noteShown(s.Sector)
		}
	case events.TypeScan:
		var sc events.Scan
		if json.Unmarshal(line, &sc) != nil {
			return
		}
		for i := range sc.Sectors {
			switch v := sc.Sectors[i].SectorView; sc.Kind {
			case "holo", "probe":
				h.views[v.Sector] = &v
				h.noteShown(v.Sector)
			case "density":
				// What Attack compares to see where a fleeing ship went.
				if d := sc.Sectors[i].Density; d != nil {
					if h.densities == nil {
						h.densities = map[int]int{}
					}
					h.densities[sc.Sectors[i].Sector] = *d
				}
			}
		}
	case events.TypeNotice:
		var n events.Notice
		if json.Unmarshal(line, &n) == nil && (n.Kind == "left_sector" || n.Kind == "destroyed_ship") && n.Who != "" {
			h.gone(n.Who)
		}
	}
}

// gone drops who from the player's sector's view: the game said the
// ship left, or the player destroyed it.
func (h *helper) gone(who string) {
	v := h.shipsView(h.w.Here)
	if v == nil {
		return
	}
	c := *v
	c.Traders = slices.DeleteFunc(slices.Clone(v.Traders), func(t events.Trader) bool { return sameTrader(t.Name, who) })
	h.views[h.w.Here] = &c
}

// sameTrader compares a display's name with a notice's: the game may
// write either with a title or in another case.
func sameTrader(a, b string) bool {
	a, b = strings.ToLower(a), strings.ToLower(b)
	return a == b || strings.HasSuffix(a, " "+b) || strings.HasSuffix(b, " "+a)
}

// shipsView is the latest view of a sector's ships, fighters and
// mines, nil if never shown.
func (h *helper) shipsView(n int) *events.SectorView {
	if v := h.views[n]; v != nil {
		return v
	}
	return h.sectorView(n)
}

// shipValue is the player's ship: its type and what one attack may
// send, None where never shown.
func shipValue(h *helper) starlark.Value {
	s := h.self.Status
	per := starlark.Value(starlark.None)
	if s.ShipLimits != nil && s.ShipLimits.FightersPerAttack > 0 {
		per = starlark.MakeInt(s.ShipLimits.FightersPerAttack)
	}
	return record(map[string]starlark.Value{"type": starlark.String(s.ShipType), "fighters_per_attack": per})
}

// fightMark is where the notices and the last combat stood when an
// action was sent, so its result can say what it did.
type fightMark struct {
	set     bool
	notices int
	combat  *events.Combat
}

func (h *helper) markFight() fightMark {
	return fightMark{set: true, notices: len(h.w.Notices), combat: h.w.LastCombat}
}

// fightFields are an action's .combat (the attack's report: None if
// it made none), .left (who left the sector meanwhile) and .destroyed
// (whose ships the player destroyed), and .stolen: the holds a steal
// took, as the game echoed them, which can be fewer than asked.
func fightFields(h *helper, m fightMark) map[string]starlark.Value {
	out := map[string]starlark.Value{"combat": starlark.None, "left": starlark.Tuple(nil), "destroyed": starlark.Tuple(nil),
		"stolen": starlark.MakeInt(0)}
	if !m.set {
		return out
	}
	if c := h.w.LastCombat; c != nil && c != m.combat {
		out["combat"] = record(map[string]starlark.Value{"who": starlark.String(c.Who),
			"sent": optInt(c.Sent), "lost": starlark.MakeInt(c.Lost), "left": optInt(c.Left),
			"killed": optInt(c.Killed), "enemy_left": optInt(c.EnemyLeft)})
	}
	var left, destroyed starlark.Tuple
	stolen := 0
	for _, n := range h.w.Notices[min(m.notices, len(h.w.Notices)):] {
		switch n.Kind {
		case "stole":
			if n.Count != nil {
				stolen += *n.Count
			}
		case "left_sector":
			left = append(left, starlark.String(n.Who))
		case "destroyed_ship":
			destroyed = append(destroyed, starlark.String(n.Who))
		}
	}
	out["left"], out["destroyed"], out["stolen"] = left, destroyed, starlark.MakeInt(stolen)
	return out
}

// refusedBusted is a steal or rob the helper won't send, why being
// stealRefusal's: 1.03d's port remembers the trader it last caught and
// busts them outright, and a game with the last-steal backport the port
// last thieved at, so the try would only cost holds. Forget hazard lets
// a busted port's through (the port forgets in time, or when it catches
// someone else).
func (h *helper) refusedBusted(action, why string) starlark.Value {
	d := &events.Done{Action: action, Reason: events.ReasonBusted}
	more := fightFields(h, fightMark{})
	more["error"] = starlark.String(why)
	return h.doneValue(d, more)
}
