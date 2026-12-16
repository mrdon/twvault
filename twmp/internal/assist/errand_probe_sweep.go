package assist

import (
	"errors"
	"fmt"
	"strings"

	"github.com/canonical/starlark/starlark"
)

// Probe sweep (bundled/probe_sweep.star): hunt other traders with
// ether probes, each sent where probe_plan says it shows the most
// sectors no earlier probe of the sweep showed, reporting every trader
// a probe sees; optionally restocking at the StarDock while credits
// stay above what the player keeps. Offered while the ship carries
// probes. No key: new items get none (stars.go).

// probeSweepItem offers Probe sweep while the ship carries probes, or
// with none aboard once the StarDock is known: a sweep that sent the
// last one would otherwise hide the item until the player bought more
// by hand. With none aboard it restocks first.
func (h *helper) probeSweepItem() (Item, bool) {
	n := h.probesAboard()
	if n < 0 || h.wrecked || n == 0 && h.w.StarDock() == 0 {
		return Item{}, false
	}
	detail, restock, want := plural(n, "probe")+" aboard", "no", h.lastCount(lastSweep, n)
	if n == 0 {
		detail, restock, want = "none aboard: restocks first", "yes", h.lastCount(lastSweep, mostProbes)
	}
	return Item{ID: "probesweep", Label: "Probe sweep", Detail: detail,
		More: "Hunt traders with ether probes: each goes where its course shows the most sectors the sweep hasn't seen, " +
			"and every trader a probe sees is reported. Probes cost no turns; restocking flies to the StarDock and back. Reports › Scripts shows how.",
		Asks: []Ask{
			{Prompt: "Probes", Default: fmt.Sprint(want), More: fmt.Sprintf("How many to send in all, restocked ones too; %d aboard.", n)},
			{Prompt: "Stop at a sighting", Default: "yes", Choices: []string{"yes", "no"}, More: "Stop as soon as a probe sees a trader's ship."},
			{Prompt: "Stop if one is destroyed", Default: "no", Choices: []string{"yes", "no"}, More: "Stop when a probe is destroyed by someone's fighters (their owner gets mail naming you)."},
			{Prompt: "Restock at StarDock", Default: restock, Choices: []string{"yes", "no"}, More: "When the probes run out, even with the last one sent, fly to the StarDock, buy more (3,000 credits each) and come back."},
			{Prompt: "Keep credits", Default: "0", More: "Don't restock with this many credits or fewer."},
			{Prompt: "Stop at a planet", Default: "no", Choices: []string{"yes", "no"}, More: "Stop as soon as a probe shows a planet that isn't yours or your corporation's (Terra in Sol doesn't count)."},
			h.keepAsk(),
		}}, true
}

// mostProbes is how many probes 1.03d lets a ship carry.
const mostProbes = 25

// lastSweep is the notebook's key for Probe sweep's last count.
const lastSweep = "sweep.probes"

func init() {
	bundledItems["probesweep"] = func(h *helper, _ string, a []string) (*scriptErrand, string, error) {
		return h.probeSweepErrand(a)
	}
	builtinParams["last_probe"] = nil
	queries["last_probe"] = noArgs("last_probe", func(h *helper) starlark.Value {
		p := h.w.Probe
		if len(p.Route) == 0 && p.DiedIn == 0 {
			return starlark.None
		}
		return record(map[string]starlark.Value{"shows": ints(p.Route), "destroyed_in": optInt(nonZero(p.DiedIn))})
	})
}

func nonZero(n int) *int {
	if n == 0 {
		return nil
	}
	return &n
}

// probeSweepErrand reads Probe sweep's answers into its bundled script.
func (h *helper) probeSweepErrand(answers []string) (*scriptErrand, string, error) {
	aboard := h.probesAboard()
	want, err := count(answer(answers, 0), h.lastCount(lastSweep, max(aboard, 1)), "probes")
	if err != nil {
		return nil, "", err
	}
	var yn [4]string
	for i, what := range []string{"Stop at a sighting", "Stop if one is destroyed", "Restock at StarDock", "Stop at a planet"} {
		slot := i + 1
		if i == 3 {
			slot = 5 // after Keep credits
		}
		switch strings.ToLower(strings.TrimSpace(answer(answers, slot))) {
		case "":
			yn[i] = map[bool]string{true: "yes", false: "no"}[i == 0 || i == 2 && aboard == 0]
		case "y", "yes":
			yn[i] = "yes"
		case "n", "no":
			yn[i] = "no"
		default:
			return nil, "", fmt.Errorf("%s? yes or no.", what)
		}
	}
	if aboard == 0 && yn[2] != "yes" {
		return nil, "", errors.New("No ether probes aboard: answer yes to Restock at StarDock.")
	}
	keep, err := wholeAnswer(answer(answers, 4), 0, "Keep credits")
	if err != nil {
		return nil, "", err
	}
	h.remember(lastSweep, want)
	e := bundled("probe_sweep", "Probe sweep", map[string]any{"probes": want, "stop_at_sighting": yn[0],
		"stop_at_loss": yn[1], "restock": yn[2], "keep_credits": keep, "stop_at_planet": yn[3]}, nil, "")
	return e, "Probe sweep", nil
}
