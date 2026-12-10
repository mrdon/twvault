package assist

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/mrdon/twvault/twmp/internal/rivals/world"
)

// Errands at the player's own planet in this sector (bundled
// deposit.star and haul.star): put credits in its citadel's treasury,
// or take a product off it and sell it at the nearest port that buys.
// Offered from what its last display showed: a citadel, or products.

// planetsHereOwn are the player's planets in this sector, by name.
func (h *helper) planetsHereOwn() []world.Planet {
	var out []world.Planet
	for _, p := range h.w.Estate.Planets {
		if p.Sector == h.w.Here && h.w.Here != 0 {
			out = append(out, *p)
		}
	}
	slices.SortFunc(out, func(a, b world.Planet) int { return strings.Compare(a.Name, b.Name) })
	return out
}

// planetItems are the deposit and haul items for the planets here.
func (h *helper) planetItems() []Item {
	if h.wrecked {
		return nil
	}
	var out []Item
	for _, p := range h.planetsHereOwn() {
		key := fmt.Sprintf("%d:%d:%s", p.Sector, p.Number, p.Name)
		if p.Citadel >= 1 {
			out = append(out, Item{ID: "deposit:" + key, Label: "Deposit in " + p.Name,
				Detail: num(int(p.Treasury)) + " cr in its treasury",
				More:   "Land on " + p.Name + ", put your credits above what you keep in its citadel's treasury, and lift off.",
				Asks: []Ask{{Prompt: "Keep credits", Default: fmt.Sprint(h.lastCount(lastDepositKeep, 0))},
					h.keepAsk()}})
		}
		var have []string
		for i, prod := range world.Products {
			if p.Amount[i] > 0 {
				have = append(have, product(prod))
			}
		}
		if len(have) > 0 {
			out = append(out, Item{ID: "haul:" + key, Label: "Haul from " + p.Name, Detail: strings.Join(have, ", "),
				More: "Land on " + p.Name + ", take a load of a product, sell it at the nearest port you know that buys it, and back for the next.",
				Asks: []Ask{{Prompt: "Product", Default: have[0], Choices: have},
					{Prompt: "Trips", Default: fmt.Sprint(h.lastCount(lastHaulTrips, 1))},
					h.keepAsk()}})
		}
	}
	return out
}

const (
	lastDepositKeep = "deposit.keep"
	lastHaulTrips   = "haul.trips"
)

// planetHere reads an item's "<sector>:<number>:<name>": the player's
// planet, in this sector.
func (h *helper) planetHere(rest string) (*world.Planet, error) {
	parts := strings.SplitN(rest, ":", 3)
	if len(parts) != 3 {
		return nil, errors.New("No such planet.")
	}
	sector, err1 := strconv.Atoi(parts[0])
	number, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil {
		return nil, errors.New("No such planet.")
	}
	p := h.own(sector, number, parts[2])
	switch {
	case p == nil:
		return nil, fmt.Errorf("%s is no longer yours.", parts[2])
	case p.Sector != h.w.Here:
		return nil, fmt.Errorf("%s is in %d: go there first.", p.Name, p.Sector)
	}
	return p, nil
}

func (h *helper) depositErrand(rest string, answers []string) (*scriptErrand, string, error) {
	p, err := h.planetHere(rest)
	if err != nil {
		return nil, "", err
	}
	keep, err := wholeAnswer(answer(answers, 0), h.lastCount(lastDepositKeep, 0), "Keep credits")
	if err != nil {
		return nil, "", err
	}
	h.remember(lastDepositKeep, keep)
	label := "Deposit in " + p.Name
	return bundled("deposit", label, map[string]any{"planet": p.Number, "name": p.Name, "keep": keep}, nil, ""), label, nil
}

func (h *helper) haulErrand(rest string, answers []string) (*scriptErrand, string, error) {
	p, err := h.planetHere(rest)
	if err != nil {
		return nil, "", err
	}
	prod, ok := groupOf(answer(answers, 0))
	if a := answer(answers, 0); a == "" {
		for i, x := range world.Products { // the first it has, as the ask's default
			if p.Amount[i] > 0 && !ok {
				prod, ok = x, true
			}
		}
	}
	if !ok {
		return nil, "", errors.New("Haul Fuel Ore, Organics or Equipment?")
	}
	trips, err := count(answer(answers, 1), h.lastCount(lastHaulTrips, 1), "trips")
	if err != nil {
		return nil, "", err
	}
	h.remember(lastHaulTrips, trips)
	label := fmt.Sprintf("Haul %s from %s", product(prod), p.Name)
	return bundled("haul", label, map[string]any{"planet": p.Number, "name": p.Name, "product": prod, "trips": trips}, nil, ""), label, nil
}
