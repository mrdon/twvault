package assist

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Planet bust (bundled/bust.star): Genesis torpedo, land, Atomic
// Detonator, again, for the experience, restocking at the StarDock.
// Offered while the ship carries both, or could buy them.

// bustItem offers Planet bust while the ship has torpedoes and
// detonators aboard (as its info last showed).
func (h *helper) bustItem() (Item, bool) {
	g := h.self.Status.Gear
	if g == nil || h.wrecked || g.GenesisTorpedoes == 0 || g.AtomicDetonators == 0 {
		return Item{}, false
	}
	exp := ""
	if e := h.self.Status.Experience; e != nil {
		exp = fmt.Sprintf("You have %s.", num(*e))
	}
	return Item{ID: "bust", Key: "B", Label: "Planet bust",
		Detail: fmt.Sprintf("%d %s · %s", g.GenesisTorpedoes, map[bool]string{true: "torpedo", false: "torpedoes"}[g.GenesisTorpedoes == 1],
			plural(g.AtomicDetonators, "detonator")),
		More: "Make a planet with a Genesis torpedo, land, blow it up with an Atomic Detonator, and again, for the experience. Reports › Scripts shows how.",
		Asks: []Ask{
			{Prompt: "Until experience", Default: fmt.Sprint(h.lastCount(lastBustExp, 0)), More: strings.TrimSpace("0: until the torpedoes or detonators run out. " + exp)},
			{Prompt: "Restock at StarDock", Default: "yes", Choices: []string{"yes", "no"}, More: "When either runs out, fly to the StarDock, buy as many as you can, and come back here."},
			{Prompt: "Keep credits", Default: "0", More: "Don't restock with this many credits or fewer."},
			h.keepAsk(),
		}}, true
}

// lastBustExp is the notebook's key for Planet bust's last target.
const lastBustExp = "bust.exp"

// bustErrand reads Planet bust's answers into its bundled script.
func (h *helper) bustErrand(answers []string) (*scriptErrand, string, error) {
	until, err := wholeAnswer(answer(answers, 0), h.lastCount(lastBustExp, 0), "Until experience")
	if err != nil {
		return nil, "", err
	}
	restock := strings.ToLower(strings.TrimSpace(answer(answers, 1)))
	switch restock {
	case "":
		restock = "yes"
	case "y", "yes":
		restock = "yes"
	case "n", "no":
		restock = "no"
	default:
		return nil, "", errors.New("Restock at StarDock? yes or no.")
	}
	keep, err := wholeAnswer(answer(answers, 2), 0, "Keep credits")
	if err != nil {
		return nil, "", err
	}
	h.remember(lastBustExp, until)
	e := bundled("bust", "Planet bust", map[string]any{"until": until, "restock": restock, "keep_credits": keep}, nil, "")
	return e, "Planet bust", nil
}

// wholeAnswer reads a number of 0 or more, blank for def.
func wholeAnswer(a string, def int, what string) (int, error) {
	a = strings.ReplaceAll(strings.TrimSpace(a), ",", "")
	if a == "" {
		return def, nil
	}
	n, err := strconv.Atoi(a)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("%s: a whole number, 0 or more.", what)
	}
	return n, nil
}
