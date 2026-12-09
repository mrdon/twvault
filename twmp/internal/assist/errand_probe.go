package assist

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"strings"

	"github.com/mrdon/twvault/internal/events"
)

// probe sends ether probes into unknown space, one after another: each
// shows every sector on the game's course to where it is sent (a scan
// event, kind probe) and costs no turns. Each goes to a sector neither
// seen nor scanned yet, picked at random as the rivals pick theirs, so
// its course crosses space the player hasn't looked at.
type probe struct {
	running
	want, fired int
	to          int          // the first probe's sector, 0 to pick
	saw         map[int]bool // sectors the probes reported
	lost        int          // probes destroyed short of where they were sent
	dest        int          // where the probe under way was sent
}

func (e *probe) label() string { return "Probing" }
func (e *probe) progress() string {
	return fmt.Sprintf("%d of %d probes, %s", e.fired, e.want, plural(len(e.saw), "sector"))
}
func (e *probe) summary() string {
	s := fmt.Sprintf(" %s sent, %s seen", plural(e.fired, "probe"), plural(len(e.saw), "sector"))
	if e.lost > 0 {
		s += fmt.Sprintf(", %d destroyed on the way", e.lost)
	}
	return s + "."
}

func (e *probe) next(h *helper, d *events.Done) (step, end) {
	w := h.w
	if d != nil {
		if !d.OK {
			if e.fired == 0 {
				return step{}, fail(failed(d))
			}
			return step{}, done("Out of probes." + e.summary())
		}
		e.fired++
		if e.saw == nil {
			e.saw = map[int]bool{}
		}
		for _, s := range w.Probe.Route {
			e.saw[s] = true
		}
		if r := w.Probe.Route; len(r) == 0 || r[len(r)-1] != e.dest {
			e.lost++
			if w.Probe.DiedIn != 0 {
				h.said(fmt.Sprintf("Probe destroyed entering %d.", w.Probe.DiedIn))
			}
		}
	}
	switch {
	case e.stopped:
		return step{}, stopped("Stopped." + e.summary())
	case e.fired >= e.want:
		return step{}, done("Done." + e.summary())
	}
	to := 0
	if e.fired == 0 {
		to = e.to
	}
	if to == 0 {
		to = w.ProbeTarget(rand.IntN)
	}
	if to == 0 {
		return step{}, done("No unknown sectors left to probe." + e.summary())
	}
	e.dest = to
	return step{"probe", map[string]any{"sector": to}}, end{}
}

// probesAboard is the ether probes the ship carries, -1 while the gear
// is unknown.
func (h *helper) probesAboard() int {
	if h.self.Status.Gear == nil {
		return -1
	}
	return h.self.Probes()
}

// probeItem offers to send probes while the ship carries some.
func (h *helper) probeItem() (Item, bool) {
	n := h.probesAboard()
	if n <= 0 || h.wrecked {
		return Item{}, false
	}
	return Item{ID: "probe", Key: "E", Label: "Probe", Detail: plural(n, "probe") + " aboard",
		More: "Send ether probes into sectors you haven't seen: each shows every sector on its way there. No turns.",
		Asks: []Ask{{Prompt: "Probes", Default: fmt.Sprint(h.lastCount(lastProbes, 1)), More: fmt.Sprintf("How many to send, of the %d aboard.", n)},
			{Prompt: "To sector", More: "Blank: a sector you haven't seen, at random."}}}, true
}

// probeErrand reads Probe's answers: how many, and where the first goes.
func (h *helper) probeErrand(answers []string) (*probe, string, error) {
	n := h.probesAboard()
	if n == 0 {
		return nil, "", errors.New("No ether probes aboard.")
	}
	want, err := count(answer(answers, 0), h.lastCount(lastProbes, 1), "probes")
	if err != nil {
		return nil, "", err
	}
	h.remember(lastProbes, want)
	if n > 0 {
		want = min(want, n)
	}
	e := &probe{want: want}
	if a := strings.TrimSpace(answer(answers, 1)); a != "" {
		if e.to, err = h.sector(a); err != nil {
			return nil, "", err
		}
	}
	return e, "Probe " + plural(want, "sector"), nil
}
