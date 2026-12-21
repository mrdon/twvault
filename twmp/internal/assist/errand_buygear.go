package assist

import (
	"errors"
	"fmt"
	"strings"
)

// Buy gear: holds, fighters or shields, at the nearest place that
// sells them (a class 0 port such as Sol, or the StarDock's
// Shipyards), flying there first if the ship isn't already in it.

const lastGearCount = "buygear.count"

// gearItems are what the item buys, as buy() names them.
var gearItems = []string{"holds", "fighters", "shields"}

// buyGearItem offers Buy gear wherever a shop is known and reachable.
func (h *helper) buyGearItem() (Item, bool) {
	s, ok := h.nearestGearShop()
	if !ok || h.wrecked {
		return Item{}, false
	}
	where := fmt.Sprintf("at %d", s)
	if v := h.sectorView(s); v != nil && v.Port != nil && v.Port.Name != "" {
		where = fmt.Sprintf("at %s (%d)", v.Port.Name, s)
	}
	if s != h.w.Here {
		if hops, ok := h.hopsFrom(h.w.Here)[s]; ok {
			where += fmt.Sprintf(", %d hops", hops)
		}
	}
	return Item{ID: "buygear", Label: "Buy holds, fighters or shields", Detail: where,
		More: "Buy cargo holds, fighters or shields at the nearest place that sells them: a class 0 port (Sol in sector 1, Alpha Centauri, Rylos) or the StarDock's Shipyards. Flies there first if the ship isn't in it. How many: a number, or max for as many as the credits and ship allow.",
		Asks: []Ask{
			{Prompt: "Buy", Default: "holds", Choices: gearItems},
			{Prompt: "How many", Default: fmt.Sprint(h.lastCount(lastGearCount, 10))},
			h.keepAsk(),
		}}, true
}

func (h *helper) buyGearErrand(_ string, answers []string) (*scriptErrand, string, error) {
	s, ok := h.nearestGearShop()
	if !ok {
		return nil, "", errors.New("No class 0 port or StarDock known yet.")
	}
	item := strings.ToLower(answer(answers, 0))
	switch item {
	case "":
		item = "holds"
	case "hold", "cargo holds", "cargo hold":
		item = "holds"
	case "fighter":
		item = "fighters"
	case "shield":
		item = "shields"
	}
	if item != "holds" && item != "fighters" && item != "shields" {
		return nil, "", errors.New("Buy holds, fighters or shields?")
	}
	var n any
	label := "Buy max " + item
	if a := answer(answers, 1); strings.EqualFold(a, "max") {
		n = "max"
	} else {
		c, err := count(a, h.lastCount(lastGearCount, 10), item)
		if err != nil {
			return nil, "", err
		}
		h.remember(lastGearCount, c)
		n, label = c, fmt.Sprintf("Buy %d %s", c, item)
	}
	if h.hazard(s) {
		return nil, "", errors.New(h.keepOut(s))
	}
	e := bundled("buy_gear", label, map[string]any{"item": item, "count": n, "shop": s}, nil, "")
	e.goes = s != h.w.Here
	return e, label, nil
}
