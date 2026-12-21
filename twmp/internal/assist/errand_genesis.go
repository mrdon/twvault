package assist

import (
	"errors"
	"fmt"
	"strings"
)

// Make a planet (bundled/genesis.star): launch a Genesis torpedo in the
// ship's sector and name the planet, as 1.03d's U asks. Offered while
// the ship carries a torpedo, or before its gear has been looked at
// (the script looks first), so "use the Genesis torpedo" is one order.

// lastPlanetName is the notebook's key for the last planet name given.
const lastPlanetName = "genesis.name"

// defaultPlanetName is the name offered before the player has given one.
const defaultPlanetName = "Kelvin"

// genesisItem offers Make a planet here.
func (h *helper) genesisItem() (Item, bool) {
	g := h.self.Status.Gear
	if h.wrecked || (g != nil && g.GenesisTorpedoes == 0) {
		return Item{}, false
	}
	detail := "Genesis torpedo"
	if g != nil {
		detail = fmt.Sprintf("%d %s", g.GenesisTorpedoes, map[bool]string{true: "Genesis torpedo", false: "Genesis torpedoes"}[g.GenesisTorpedoes == 1])
	}
	return Item{ID: "genesis", Label: "Make a planet here",
		Detail: fmt.Sprintf("in %d · %s", h.w.Here, detail),
		More:   "Create a planet in this sector: launch a Genesis torpedo and name the planet it makes. A name already taken here gets a number after it.",
		Asks: []Ask{
			{Prompt: "Planet name", Default: h.lastOr(lastPlanetName, defaultPlanetName)},
			h.keepAsk(),
		}}, true
}

// genesisErrand reads Make a planet's answers into its bundled script.
func (h *helper) genesisErrand(_ string, answers []string) (*scriptErrand, string, error) {
	name := strings.Join(strings.Fields(answer(answers, 0)), " ")
	if name == "" {
		name = h.lastOr(lastPlanetName, defaultPlanetName)
	}
	if len(name) > 39 {
		return nil, "", errors.New("Planet name: up to 39 characters.")
	}
	h.remember(lastPlanetName, name)
	label := "Make planet " + name
	return bundled("genesis", label, map[string]any{"name": name}, nil, ""), label, nil
}
