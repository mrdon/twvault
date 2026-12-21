package assist

import (
	"slices"
	"strings"
	"testing"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/world"
)

// fogHelper is dryWarps with no ports known, the ship at 5, next to
// the unexplored 8: any pair is still to be found.
func fogHelper(t *testing.T) *helper {
	t.Helper()
	h := &helper{w: plainWorld(), self: world.New(), prompt: events.PromptCommand, start: true}
	for s, ws := range dryWarps {
		applyEv(t, h, map[string]any{"type": events.TypeSector, "sector": s, "warps": ws})
	}
	applyEv(t, h, map[string]any{"type": events.TypeStatus, "sector": 5, "turns": 200, "credits": 10000,
		"holds": 20, "holds_empty": 20, "cargo": map[string]any{"fuel_ore": 0, "organics": 0, "equipment": 0},
		"gear": map[string]any{"scanner": "density"}})
	return h
}

// beatCount is how many beats of kind k the scene has, and how many of
// them are guesses.
func beatCount(sc *Scene, k string) (n, guess int) {
	for _, b := range sc.Beats {
		if b.T == k {
			n++
			if b.Guess {
				guess++
			}
		}
	}
	return n, guess
}

func placeholders(sc *Scene) int {
	n := 0
	for _, s := range sc.World.Sectors {
		if s.S < 0 {
			if !s.Guess || !s.Fog {
				panic("a placeholder not marked a guess")
			}
			n++
		}
	}
	return n
}

func TestDryRunExploreTen(t *testing.T) {
	h := fogHelper(t)
	sc := h.planScene(script(t, "    explore(10)\n"))
	end := sc.Beats[len(sc.Beats)-1]
	if end.T != beatEnd || end.Kind != NoteDone || end.Turns != 10 {
		t.Fatalf("end %+v; beats %s", end, kinds(sc))
	}
	// 8 is the one real unexplored sector; nine placeholders lie past it.
	if n, g := beatCount(sc, beatExplore); n != 10 || g != 9 {
		t.Fatalf("explores %d (%d guesses): %s", n, g, kinds(sc))
	}
	if n := placeholders(sc); n != 9 {
		t.Fatalf("placeholders %d", n)
	}
	if _, g := beatCount(sc, beatScan); g != 9 {
		t.Fatalf("scans: %s", kinds(sc))
	}
	if !slices.ContainsFunc(sc.World.Warps, func(w [2]int) bool { return w == [2]int{8, -1} }) {
		t.Fatalf("warps %v", sc.World.Warps)
	}
	texts := stepTexts(sc)
	if !slices.Contains(texts, "Explore ~9 unknown sectors past the map, scanning ahead (illustrative)") {
		t.Fatalf("steps %q", texts)
	}
	if !strings.Contains(sc.Unknown, "placeholders") {
		t.Fatalf("unknown %q", sc.Unknown)
	}
}

func TestDryRunExploreUntilPair(t *testing.T) {
	h := fogHelper(t)
	sc := h.planScene(script(t, "    while not pairs():\n        explore(1)\n    p = pairs()[0]\n    pair(p.buy, p.sell, rounds = 5)\n"))
	end := sc.Beats[len(sc.Beats)-1]
	if end.Kind != NoteDone || end.Turns != 25 {
		t.Fatalf("end %+v; beats %s", end, kinds(sc))
	}
	find := sc.Beats[slices.IndexFunc(sc.Beats, func(b Beat) bool { return b.T == beatFind })]
	if !find.Guess || len(find.Path) != 2 || find.Path[0] >= 0 || find.Path[1] >= 0 {
		t.Fatalf("find %+v", find)
	}
	if _, g := beatCount(sc, beatExplore); g != findAfter {
		t.Fatalf("searched %d: %s", g, kinds(sc))
	}
	if n, g := beatCount(sc, beatTrade); n == 0 || g != n {
		t.Fatalf("trades %d/%d: %s", g, n, kinds(sc))
	}
	if n, _ := beatCount(sc, beatLoop); n != 1 {
		t.Fatalf("no loop: %s", kinds(sc))
	}
	for _, s := range sc.World.Sectors {
		if s.S == find.Path[0] && s.Port != "???" {
			t.Fatalf("pair port %+v", s)
		}
	}
	texts := stepTexts(sc)
	for _, want := range []string{"Explore ~4 unknown sectors past the map, scanning ahead (illustrative)",
		"Find a trading pair (illustrative)", "Trade at the pair's port (illustrative)",
		"Cross to the pair's other port (1 turn)"} {
		if !slices.Contains(texts, want) {
			t.Fatalf("no %q in %q", want, texts)
		}
	}
	for _, s := range texts {
		if strings.Contains(s, "-") && !strings.HasPrefix(s, "Repeat") {
			t.Fatalf("a placeholder's number in %q", s)
		}
	}
}
