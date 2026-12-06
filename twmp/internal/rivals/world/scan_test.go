package world

import (
	"slices"
	"testing"
)

// A day of probes into another trader's fighter in 846 (captured,
// registered 1.03d): the scans say where each died, mid-route and on
// the first hop from 423, so the rival knows 846 stops probes without
// reckoning it from a course.
func TestProbeDiedIn(t *testing.T) {
	w := replay(t, "day_probe_destroyed.jsonl")
	if w.Probe.DiedIn != 846 || len(w.Probe.Route) != 0 {
		t.Errorf("last probe died in %d after %v, want 846 after none", w.Probe.DiedIn, w.Probe.Route)
	}
	if !w.ProbeStops(846) || !slices.Equal(w.ProbeDeaths(), []int{846}) {
		t.Errorf("probe deaths %v, want [846]", w.ProbeDeaths())
	}
	if !slices.Contains(w.Links[593], 423) {
		t.Errorf("links from 593 %v: the probes went by 423", w.Links[593])
	}
}
