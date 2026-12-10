package assist

import (
	"errors"
	"fmt"

	"github.com/canonical/starlark/starlark"
)

const stopOnHelp = `meta's stop_on: a dict of "damage", "density", "anomaly" (True or False) and "turns" (a number; 0: no limit).`

// metaStopOn reads meta's "stop_on" over the defaults.
func metaStopOn(md *starlark.Dict) (StopOn, error) {
	so := DefaultStopOn
	v, ok, _ := md.Get(starlark.String("stop_on"))
	if !ok {
		return so, nil
	}
	d, ok := v.(*starlark.Dict)
	if !ok {
		return so, errors.New(stopOnHelp)
	}
	for _, kv := range d.Items() {
		k, _ := starlark.AsString(kv[0])
		b, isBool := kv[1].(starlark.Bool)
		switch k {
		case "damage", "density", "anomaly":
			if !isBool {
				return so, errors.New(stopOnHelp)
			}
			*map[string]*bool{"damage": &so.Damage, "density": &so.Density, "anomaly": &so.Anomaly}[k] = bool(b)
		case "turns":
			n, err := starlark.AsInt32(kv[1])
			if err != nil || n < 0 || isBool {
				return so, errors.New(stopOnHelp)
			}
			so.Turns = n
		default:
			return so, errors.New(stopOnHelp)
		}
	}
	return so, nil
}

// scriptStops is the stop_on of the script running, nil when none is.
func (h *helper) scriptStops() *StopOn {
	if s, ok := h.errand.(*scriptErrand); ok {
		so := s.sc.StopOn
		if s.sc.Builtin {
			so = StopOn{Damage: true}
		}
		return &so
	}
	return nil
}

// stopFor stops the script running at its next step, for why.
func (h *helper) stopFor(why string) {
	if h.harm == "" {
		h.harm = why
	}
}

// spentStop stops a script that has spent its stop_on's turns. Turns
// are those left, -1 while unknown: a run that started not knowing
// counts from when it first knows.
func (h *helper) spentStop() {
	s, ok := h.errand.(*scriptErrand)
	so := h.scriptStops()
	now := h.w.Turns()
	if !ok || so == nil || so.Turns == 0 || now < 0 {
		return
	}
	if s.turnsAt < 0 {
		s.turnsAt = now
	}
	if spent := s.turnsAt - now; spent >= so.Turns {
		h.stopFor(fmt.Sprintf("Stopped: %s spent.", plural(spent, "turn")))
	}
}

// suspectStop stops a script whose stop_on asks, when a scan newly
// suspects sector s for z.
func (h *helper) suspectStop(s int, z suspect) {
	so := h.scriptStops()
	switch {
	case so == nil:
	case z.Why != "" && so.Anomaly:
		h.stopFor(fmt.Sprintf("Stopped: %s in %d.", z.Why, s))
	case z.Why == "" && so.Density:
		h.stopFor(fmt.Sprintf("Stopped: unexplained density %d in %d.", z.Density, s))
	}
}
