package game

import "testing"

// Every 1.0x fills its uninitialized RAM (see tw1StaleRAM), or a new
// trader's first move, before any course plot, warns "marked sector N
// to be avoided". TestRecordReplay103d plays that move on 1.03d (its
// playPlan fails on the warning); the fill works the same for each
// version, so the others only need it set.
func TestNoAvoidWarningTW1(t *testing.T) {
	for _, id := range []string{"1.01", "1.03", "1.03d"} {
		v, err := Lookup(id)
		if err != nil {
			t.Fatal(err)
		}
		if v.StaleRAM != tw1StaleRAM {
			t.Errorf("%s: StaleRAM %#x, want %#x", id, v.StaleRAM, tw1StaleRAM)
		}
	}
}
