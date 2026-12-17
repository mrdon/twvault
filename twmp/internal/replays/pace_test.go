package replays

import (
	"fmt"
	"testing"
)

// A helper's chase that ran through in a few timer ticks is spread out
// so each screen shows; a long pause is cut; output outside the range
// keeps its place relative to it.
func TestPace(t *testing.T) {
	at := func(ms ...int64) []Chunk {
		var cs []Chunk
		for _, m := range ms {
			cs = append(cs, Chunk{At: m})
		}
		return cs
	}
	times := func(cs []Chunk) string {
		var out []int64
		for _, c := range cs {
			out = append(out, c.At)
		}
		return fmt.Sprint(out)
	}
	// 1000 before; the range is 2000-10000: a burst at 2100-2215, a
	// 6-second pause, one more screen at 8300; 12000 after.
	cs, end := pace(at(1000, 2100, 2155, 2215, 8300, 12000), 2000, 10000)
	if got, want := times(cs), "[1000 2100 2400 2700 4200 7900]"; got != want {
		t.Errorf("paced %s, want %s", got, want)
	}
	if end != 4200+1700 {
		t.Errorf("end %d, want the last screen held 1.7s", end)
	}
	// Nothing in range: a still screen, held.
	cs, end = pace(at(1000, 9000), 2000, 8000)
	if got, want := times(cs), "[1000 6000]"; got != want || end != 5000 {
		t.Errorf("still: %s end %d, want %s end 5000", got, end, want)
	}
}
