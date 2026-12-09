package clip

import (
	"math"
	"time"
)

// CutIdle is the longest pause with Filters.CutDeadTime: long enough to
// see that the game waited, short enough to skip the player thinking.
const CutIdle = 100 * time.Millisecond

// timeline moves each write of the clip's range from the session's
// clock to the clip's, applying the timeline filters in a fixed order:
//
//  1. pauses are capped (MaxIdle, or CutIdle to cut dead time), so the
//     modem below has the same squeezed session to send;
//  2. at a baud rate, a write starts once it was written and the one
//     before has arrived, and arrives a piece per frame at baud/10
//     characters a second (pieces may split escape sequences: the
//     screen model takes bytes one at a time);
//  3. a timelapse divides every time.
//
// The clip's clock starts at 0 at the range's start.
type timeline struct {
	idle  time.Duration
	cps   float64 // characters a second; 0 as played
	step  time.Duration
	speed time.Duration

	last     time.Duration // the previous write, on the session's clock
	squeezed time.Duration // the previous write, its pauses capped
	arrived  time.Duration // when the modem finished the previous write
	end      time.Duration // the latest time placed, on the clip's clock
}

func newTimeline(o Options) *timeline {
	t := &timeline{idle: o.MaxIdle, step: o.MinFrame, speed: 1, last: o.From}
	if o.Filters.CutDeadTime {
		t.idle = min(t.idle, CutIdle)
	}
	if o.Filters.Baud > 0 {
		t.cps = float64(o.Filters.Baud) / 10
	}
	if o.Filters.Timelapse > 1 {
		t.speed = time.Duration(o.Filters.Timelapse)
	}
	return t
}

// place puts p, written at at on the session's clock, on the clip's
// clock, calling put with each piece in order.
func (t *timeline) place(at time.Duration, p []byte, put func(at time.Duration, p []byte)) {
	t.squeezed += min(at-t.last, t.idle)
	t.last = at
	if t.cps == 0 {
		t.put(t.squeezed, p, put)
		return
	}
	start := max(t.squeezed, t.arrived)
	per := max(1, int(t.cps*t.step.Seconds())) // characters a frame
	for i := 0; i < len(p); i += per {
		j := min(len(p), i+per)
		t.put(start+t.sending(i), p[i:j], put)
	}
	t.arrived = start + t.sending(len(p))
}

// sending is how long n characters take at the baud rate.
func (t *timeline) sending(n int) time.Duration {
	// Rounded, so a frame's worth is exactly a frame apart and pieces
	// aren't joined by MinFrame.
	return time.Duration(math.Round(float64(n) / t.cps * float64(time.Second)))
}

func (t *timeline) put(at time.Duration, p []byte, put func(time.Duration, []byte)) {
	at /= t.speed
	t.end = max(t.end, at)
	put(at, p)
}
