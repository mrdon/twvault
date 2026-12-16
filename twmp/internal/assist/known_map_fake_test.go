package assist_test

import (
	"context"
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/assist"
)

// warpMapAsked answers the warp_map action: the map and done, or, with
// none, an error as events.Log rejects an action the version lacks.
func (g *fakeGame) warpMapAsked(id string) {
	g.mu.Lock()
	m := g.warpMap
	g.mapAsks++
	g.mu.Unlock()
	if m == nil {
		g.emit(map[string]any{"type": events.TypeError, "id": id, "error": "warp_map: this game's warps can't be read"})
		return
	}
	g.emit(map[string]any{"type": events.TypeWarpMap, "source": "file", "warps": m})
	g.emit(map[string]any{"type": events.TypeDone, "id": id, "action": events.TypeWarpMap, "ok": true})
}

// A helper that came in without the warp map (the fake never sends it
// at the start) asks for it once; routes and known_warps then span
// sectors never seen, which stay unexplored.
func TestHelperAsksForTheWarpMap(t *testing.T) {
	a := &fakeAnswerer{}
	c := playWith(t, assist.Options{Scripts: scripts(), Answerer: a}, func(g *fakeGame) {
		g.warpMap = [][]int{{2}, {1, 3}, {2, 4}, {3, 5}, {4}}
	})
	v := traderView(t, c, a)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	kw, err := v.KnownWarps(ctx, 0, 10)
	if err != nil || kw.Near != 1 || len(kw.Sectors) != 5 {
		t.Fatalf("known warps %+v %v", kw, err)
	}
	far := kw.Sectors[4]
	if far.Sector != 5 || far.Hops != 4 || far.Seen || len(far.Warps) != 1 {
		t.Errorf("sector 5 from the map: %+v", far)
	}
	if !kw.Sectors[0].Seen {
		t.Errorf("sector 1 is where the ship is: %+v", kw.Sectors[0])
	}
	c.g.mu.Lock()
	asks := c.g.mapAsks
	c.g.mu.Unlock()
	if asks != 1 {
		t.Errorf("asked %d times, want once", asks)
	}
}

// A game without the map refuses it: the helper asks once and carries
// on quietly, its map what the player saw.
func TestHelperWithoutTheWarpMap(t *testing.T) {
	a := &fakeAnswerer{}
	c := playWith(t, assist.Options{Scripts: scripts(), Answerer: a})
	c.g.reveal(2, 3)
	v := traderView(t, c, a)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	kw, err := v.KnownWarps(ctx, 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range kw.Sectors {
		if s.Sector > 4 {
			t.Errorf("a sector beyond what was shown: %+v", s)
		}
	}
	c.g.mu.Lock()
	asks := c.g.mapAsks
	c.g.mu.Unlock()
	if asks != 1 {
		t.Errorf("asked %d times, want once", asks)
	}
}
