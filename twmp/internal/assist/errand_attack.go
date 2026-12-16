package assist

import (
	"errors"
	"fmt"
	"strings"

	"github.com/mrdon/twvault/internal/events"
)

// Attack (bundled/attack.star): attack a ship in this sector with the
// fighters it needs, round after round, and follow it a warp if it
// flees and a density scan (or, failing that, a holo scan) shows where. Offered while the latest view of
// the sector shows another trader's ship, an alien's or a Ferrengi's,
// good or evil, and the ship has fighters. Federal ships are left
// alone: the helper never aims at the Federation.

// targets are the ships here an attack can be aimed at, as the latest
// view of the sector showed them.
func (h *helper) targets() []events.Trader {
	v := h.shipsView(h.w.Here)
	if v == nil {
		return nil
	}
	var out []events.Trader
	for _, t := range v.Traders {
		if t.Kind != "federal" && t.Name != "" && !sameTrader(t.Name, h.self.Status.Trader) {
			out = append(out, t)
		}
	}
	return out
}

// attackable refuses a script's attack on a Federal ship here, as the
// latest view of the sector showed it: who is any (the action's who).
func (h *helper) attackable(who any) error {
	name, _ := who.(string)
	v := h.shipsView(h.w.Here)
	if name == "" || v == nil {
		return nil
	}
	for _, t := range v.Traders {
		if t.Kind == "federal" && sameTrader(t.Name, name) {
			return fmt.Errorf("attack: %s is a Federal ship; scripts don't attack the Federation", t.Name)
		}
	}
	return nil
}

func (h *helper) attackItem() (Item, bool) {
	s := h.self.Status
	ts := h.targets()
	if h.wrecked || len(ts) == 0 || s.Fighters == nil || *s.Fighters == 0 {
		return Item{}, false
	}
	var names []string
	for _, t := range ts {
		names = append(names, t.Name)
	}
	detail := plural(len(ts), "ship")
	if len(ts) == 1 {
		detail = ts[0].Name
		if f := ts[0].Fighters; f != nil {
			detail += " · " + plural(*f, "fighter")
		}
	}
	return Item{ID: "attack", Label: "Attack", Detail: detail,
		More: "Attack a ship here, a trader's, an alien's or a Ferrengi's, with about the fighters it needs (its fighters × its ship's odds / yours), round after round. " +
			"Attacking a good one costs you alignment, destroying it a lot more; in FedSpace the Federation stops attacks on good, new ships. " +
			"If it flees, follow it a warp to the neighbour whose density rose (a density scan before and after, no turns; a holo scan, 1 turn, when that can't tell), never into a hazard, FedSpace or someone's fighters. " +
			"Reports › Scripts shows how.",
		Asks: []Ask{
			{Prompt: "Target", Default: names[0], Choices: names},
			{Prompt: "Keep fighters", Default: fmt.Sprint(h.lastCount(lastAttackKeep, 0)),
				More: fmt.Sprintf("Never send these: stop when the fighters to spare are fewer than the target needs. You have %s.", num(*s.Fighters))},
			{Prompt: "Follow with shields of", Default: fmt.Sprint(h.lastCount(lastAttackShields, 0)),
				More: "Follow a fleeing ship only with at least these shields."},
			{Prompt: "Follow it", Default: fmt.Sprint(h.lastCount(lastAttackFollows, 3)),
				More: "Warps to follow a ship that flees; 0 never follows. The game doesn't say where it went: a long range scanner finds it."},
			h.keepAsk(),
		}}, true
}

const (
	lastAttackKeep    = "attack.keep"
	lastAttackShields = "attack.shields"
	lastAttackFollows = "attack.follows"
)

// attackErrand reads Attack's answers into its bundled script.
func (h *helper) attackErrand(answers []string) (*scriptErrand, string, error) {
	target := ""
	for _, t := range h.targets() {
		if a := answer(answers, 0); a != "" && sameTrader(t.Name, a) || a == "" && target == "" {
			target = t.Name
		}
	}
	if target == "" {
		return nil, "", errors.New("That ship isn't here.")
	}
	var n [3]int
	for i, ask := range []struct {
		key, what string
		def       int
	}{{lastAttackKeep, "Keep fighters", 0}, {lastAttackShields, "Follow with shields of", 0}, {lastAttackFollows, "Follow it", 3}} {
		v, err := wholeAnswer(answer(answers, i+1), h.lastCount(ask.key, ask.def), ask.what)
		if err != nil {
			return nil, "", err
		}
		n[i] = v
	}
	if n[2] > 20 {
		return nil, "", errors.New("Follow it: 20 warps at most.")
	}
	h.remember(lastAttackKeep, n[0])
	h.remember(lastAttackShields, n[1])
	h.remember(lastAttackFollows, n[2])
	label := "Attack " + strings.TrimSpace(target)
	return bundled("attack", label, map[string]any{"target": target, "keep_fighters": n[0],
		"keep_shields": n[1], "follows": n[2]}, nil, ""), label, nil
}
