package goals

import (
	"testing"

	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
)

// A warlord goes for the pile of tolls paying most a move, and only for
// piles worth more than trading the moves there and back would make.
func TestNextCollect(t *testing.T) {
	w := realmWorld()
	for _, s := range []int{21, 22, 32} {
		w.Claim(s, 50)
	}
	w.Realm.Tolls = map[int]int{21: 1500, 22: 9000, 32: 40000, 33: 50000}
	r := &agent.Rival{W: w, P: warlord}
	w.TurnWorth = 1000
	// 21: under CollectMin; 22: 2 moves, 4,500 a move; 32: 5 moves,
	// 8,000 a move; 33: not one of its sectors.
	if s, moves := nextCollect(r, nil); s != 32 || moves != 5 {
		t.Errorf("next collect %d in %d moves, want 32 in 5", s, moves)
	}
	w.TurnWorth = 5000 // 32's 40,000 no longer pays 10 moves' trading
	if s, _ := nextCollect(r, nil); s != 0 {
		t.Errorf("next collect %d, want none worth it", s)
	}
}

// Tolls at a pair's ports come off its round trip as the persona
// weighs them.
func TestPairTolls(t *testing.T) {
	w := realmWorld()
	w.Guards = map[int]world.Guard{30: {Owner: "Zed", Count: 50, Mode: "toll"}, 31: {Owner: "Zed", Count: 60, Mode: "defensive"}}
	r := &agent.Rival{W: w, P: agent.Presets["merchant"]}
	if got := pairTolls(r, *w.LastPair); got != 250*r.P.TollWeight()/100 {
		t.Errorf("pair tolls %d, want %d", got, 250*r.P.TollWeight()/100)
	}
}
