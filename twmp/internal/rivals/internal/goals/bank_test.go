package goals

import (
	"testing"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
)

// A pair across a toll: sectors 1-2-3-4 in a line, 60 toll fighters in
// 3 (300 credits), the pair 1 -> 4, the StarDock at 2.
func tollWorld(credits int64) *world.World {
	w := world.New()
	w.Status.Credits = &credits
	for s, ws := range map[int][]int{1: {2}, 2: {1, 3}, 3: {2, 4}, 4: {3}} {
		w.Sectors[s] = &events.Sector{Warps: ws}
	}
	w.Guards = map[int]world.Guard{3: {Owner: "Zed", Count: 60, Mode: "toll"}}
	w.LastPair = &world.Pair{Buy: 1, Sell: 4, Product: "equipment"}
	w.Dock, w.Here = 2, 4
	return w
}

// The reserve is the loaded leg's toll and the way home's: 300 across
// to the pair's far port, 300 from 4 back to the StarDock; working
// capital holds it above a load, and a dock buys with the rest.
func TestTollReserve(t *testing.T) {
	w := tollWorld(100_000)
	if got := TollReserve(w); got != 600 {
		t.Errorf("reserve %d, want 600", got)
	}
	holds := 60
	w.Status.Holds = &holds
	if got := working(w); got != max(10000, int64(60*60+1000+600)) {
		t.Errorf("working %d", got)
	}
	if got := spendable(w); got != (100_000-600)*9/10 {
		t.Errorf("spendable %d", got)
	}
	// Home at the StarDock: only the pair's toll.
	w.Here = 2
	if got := TollReserve(w); got != 300 {
		t.Errorf("reserve at the StarDock %d, want 300", got)
	}
	// Poor: at most a twentieth of what it has.
	w = tollWorld(4000)
	if got := TollReserve(w); got != 200 {
		t.Errorf("poor reserve %d, want 200", got)
	}
}
