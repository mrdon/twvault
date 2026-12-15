package assist

import (
	"errors"

	"github.com/canonical/starlark/starlark"
)

// Move colonists (bundled/move_colonists.star): from one of the player's
// planets to another, a load a trip. Its two questions are planet picks
// (script_planets.go), so a player with hundreds of planets picks from
// the nearest and types to find the rest.

const moveColonistsScript = "move_colonists"

// moveColonistsItem is offered at the command prompt once the player has
// two planets to move between. It has no key: a player gives it one by
// starring it.
func (h *helper) moveColonistsItem(pk *picks) (Item, bool) {
	sc := BundledScript(moveColonistsScript)
	if h.wrecked || len(pk.planets()) < 2 {
		return Item{}, false
	}
	var asks []Ask
	for _, a := range sc.Asks {
		asks = append(asks, pk.offer(sc, a))
	}
	asks[1].More = "The planet to move them to: not the one they come from."
	return Item{ID: "movecol", Label: "Move colonists", Detail: plural(len(pk.planets()), "planet"),
		More: "Ferry colonists from one of your planets to another, a load a trip, each to the same production. Reports › Scripts shows how.",
		Asks: append(asks, h.keepAsk())}, true
}

// moveColonistsErrand reads Move colonists' answers into its script,
// refusing the same planet twice before anything is sent.
func (h *helper) moveColonistsErrand(_ string, answers []string) (*scriptErrand, string, error) {
	sc := BundledScript(moveColonistsScript)
	args, err := h.scriptArgs(sc, answers)
	if err != nil {
		return nil, "", err
	}
	if answerKey(args, "source") == answerKey(args, "target") {
		return nil, "", errors.New("To: pick a planet other than the one they come from.")
	}
	e := newScriptErrand(sc, args)
	e.name = "Move colonists"
	return e, e.name, nil
}

// answerKey is a planet answer's key, "" if none.
func answerKey(args *starlark.Dict, id string) string {
	v, _, _ := args.Get(starlark.String(id))
	if r, ok := v.(starlark.HasAttrs); ok {
		if k, err := r.Attr("key"); err == nil {
			s, _ := starlark.AsString(k)
			return s
		}
	}
	return ""
}
