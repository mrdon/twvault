package replays

import "time"

// Pacing for watching a moment. The game's clock moves at timer ticks,
// and input that comes fast (a helper's errand, keys typed ahead) runs a
// whole fight through in a few ticks: played as recorded, it is a blur
// and then a still screen. A moment's chunks are retimed so each screen
// shows for at least ShowFor, and no pause (the player thinking) runs
// past Pause. The recording itself is untouched: only what is played.
const (
	ShowFor = 300 * time.Millisecond
	Pause   = 1500 * time.Millisecond
	// Hold is how long the moment's last screen stays at its end.
	Hold = 3 * time.Second
)

// pace retimes cs (in time order, on the recording's clock) inside
// [from, to]: the first chunk in range keeps its time, each one after
// comes ShowFor to Pause after the one before, and the range ends at
// most Hold after its last chunk. Chunks before from keep their times,
// chunks after to move with the range's end. It returns the retimed
// chunks and the range's new end.
func pace(cs []Chunk, from, to int64) ([]Chunk, int64) {
	show, pause, hold := ShowFor.Milliseconds(), Pause.Milliseconds(), Hold.Milliseconds()
	out := make([]Chunk, len(cs))
	prevRaw, prevNew, first := from, from, true
	newTo := to
	for i, c := range cs {
		out[i] = c
		switch {
		case c.At < from:
		case c.At <= to:
			gap := min(c.At-prevRaw, pause)
			if !first {
				gap = max(gap, show)
			}
			first = false
			prevRaw, prevNew = c.At, prevNew+gap
			out[i].At = prevNew
			newTo = prevNew + min(max(to-c.At, show), hold)
		default:
			out[i].At = c.At - to + newTo
		}
	}
	if first { // nothing in range: a still screen
		newTo = from + min(to-from, hold)
		for i := range out {
			if cs[i].At > to {
				out[i].At = cs[i].At - to + newTo
			}
		}
	}
	return out, newTo
}
