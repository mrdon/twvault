package ending

import (
	"testing"

	"github.com/mrdon/twvault/internal/tw103d/twdata"
)

func TestRanksMatchTwdata(t *testing.T) {
	if goodRanks != twdata.GoodRanks || evilRanks != twdata.EvilRanks {
		t.Error("rank titles differ from twdata's")
	}
	for e := int64(-5); e <= 70000; e++ {
		if got, want := rankLevel(e), twdata.RankLevel(int(e)); got != want {
			t.Fatalf("rankLevel(%d) = %d, twdata says %d", e, got, want)
		}
	}
	for l := 1; l < len(floors); l++ {
		if twdata.RankLevel(int(floors[l])) != l || twdata.RankLevel(int(floors[l]-1)) != l-1 {
			t.Errorf("floor of level %d is not %d", l, floors[l])
		}
	}
}

func TestRankAsThePlayerRecord(t *testing.T) {
	for _, a := range []int{-387, 0, 100} {
		for _, e := range []int64{0, 25, 26140, 33000} {
			if got, want := Rank(a, e), (twdata.Player{Alignment: a, Experience: int(e)}).Rank(); got != want {
				t.Errorf("Rank(%d, %d) = %q, want %q", a, e, got, want)
			}
		}
	}
}
