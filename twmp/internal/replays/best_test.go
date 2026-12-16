package replays

import (
	"strconv"
	"strings"
	"testing"
	"time"
)

// The best moments: clips first, then the biggest tagged moments by
// kind, at most two of a kind or of a day, shown in game order.
func TestBest(t *testing.T) {
	t0 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	n := 0
	hl := func(day int, kind, user, text string) *Highlight {
		n++
		return &Highlight{ID: strconv.Itoa(n), Kind: kind, UserID: user, Text: text,
			CreatedAt: t0.AddDate(0, 0, day-1).Add(time.Duration(n) * time.Minute)}
	}
	dayOf := func(at time.Time) int { return int(at.Sub(t0).Hours()/24) + 1 }
	ids := func(hs []*Highlight) string {
		var out []string
		for _, h := range hs {
			out = append(out, h.Kind+"@"+strconv.Itoa(dayOf(h.CreatedAt)))
		}
		return strings.Join(out, " ")
	}

	hs := []*Highlight{
		hl(1, KindTrade, "a", "Sold 10 holds of Ore for 5,000 credits"),
		hl(2, KindPlanet, "a", "Made the planet A"),
		hl(3, KindPlanet, "a", "Made the planet B"), // not a's first
		hl(3, KindTrade, "b", "Bought 250 holds of Equipment for 61,250 credits"),
		hl(4, KindMines, "a", "Hit 3 mines"), // never picked
		hl(5, KindKill, "a", "Destroyed Bob's ship"),
		hl(5, KindKill, "b", "Destroyed Ann's ship"),
		hl(5, KindPort, "a", "Destroyed the port X"), // a third on day 5
		hl(6, KindKill, "a", "Destroyed Cy's ship"),  // a third kill
		hl(7, KindClip, "b", "So close"),
		hl(8, KindRank, "a", "Now a Captain (was a Lieutenant)"),
	}
	// The clip, then kill, kill (day 5 full, and kills at two), planet
	// (a's first), trade (the biggest), in game order after the clip.
	if got, want := ids(Best(hs, dayOf, 5)), "clip@7 planet@2 trade@3 kill@5 kill@5"; got != want {
		t.Errorf("best = %s, want %s", got, want)
	}
	// Room for more: the rank comes in; never the mines, the third kill
	// or a's second planet.
	if got, want := ids(Best(hs, dayOf, 10)), "clip@7 planet@2 trade@3 kill@5 kill@5 rank@8"; got != want {
		t.Errorf("best of 10 = %s, want %s", got, want)
	}
	// Clips come first even past the cap of a day.
	clips := []*Highlight{hl(9, KindClip, "a", "1"), hl(9, KindClip, "a", "2"), hl(9, KindClip, "a", "3"),
		hl(9, KindKill, "a", "Destroyed Bob's ship")}
	if got, want := ids(Best(clips, dayOf, 5)), "clip@9 clip@9 clip@9"; got != want {
		t.Errorf("clips = %s, want %s", got, want)
	}
	if got := tradeCredits("Bought 250 holds of Equipment for 61,250 credits"); got != 61250 {
		t.Errorf("trade credits %d", got)
	}
}
