package rivals

import (
	"testing"
	"time"

	"github.com/mrdon/twvault/twmp/internal/rivals/internal/knobs"
)

// The lapse roll is the knob's share of nights, and the same night
// always decides the same way.
func TestCloakLapseRate(t *testing.T) {
	forgot := 0
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := range 1000 {
		d := Day{Name: "Krell", Seed: 7, Date: start.AddDate(0, 0, i)}
		if lapses(d) {
			forgot++
		}
		if lapses(d) != lapses(d) {
			t.Fatal("same night, different roll")
		}
	}
	if want := knobs.K.CloakLapse * 10; forgot < want-40 || forgot > want+40 {
		t.Errorf("forgot %d of 1000 nights, want about %d", forgot, want)
	}
}
