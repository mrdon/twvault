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
	if got, want := ids(Best(hs, dayOf, 5, nil)), "clip@7 planet@2 trade@3 kill@5 kill@5"; got != want {
		t.Errorf("best = %s, want %s", got, want)
	}
	// Room for more: the rank comes in; never the mines, the third kill
	// or a's second planet.
	if got, want := ids(Best(hs, dayOf, 10, nil)), "clip@7 planet@2 trade@3 kill@5 kill@5 rank@8"; got != want {
		t.Errorf("best of 10 = %s, want %s", got, want)
	}
	// Clips come first even past the cap of a day.
	clips := []*Highlight{hl(9, KindClip, "a", "1"), hl(9, KindClip, "a", "2"), hl(9, KindClip, "a", "3"),
		hl(9, KindKill, "a", "Destroyed Bob's ship")}
	if got, want := ids(Best(clips, dayOf, 5, nil)), "clip@9 clip@9 clip@9"; got != want {
		t.Errorf("clips = %s, want %s", got, want)
	}
	if got := tradeCredits("Bought 250 holds of Equipment for 61,250 credits"); got != 61250 {
		t.Errorf("trade credits %d", got)
	}
}

// Among kills and captures the biggest come first: the experience a kill
// gave, a capture's fight and citadel, more for beating a trader who
// finished higher. Those tagged before values were kept go by time.
func TestBestBiggest(t *testing.T) {
	t0 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	n := 0
	hl := func(kind, text string, value int64) *Highlight {
		n++
		return &Highlight{ID: strconv.Itoa(n), Kind: kind, UserID: "a", Text: text, Value: value,
			CreatedAt: t0.Add(time.Duration(n) * 24 * time.Hour)}
	}
	dayOf := func(at time.Time) int { return int(at.Sub(t0).Hours()/24) + 1 }
	hs := []*Highlight{
		hl(KindKill, "Destroyed Careful Carl's ship", 70),
		hl(KindKill, "Destroyed a ship", 0),
		hl(KindKill, "Destroyed Pirate Pete's ship", 2820),
		hl(KindCapture, "Captured Ferrengal from The Ferrengi", 5276),
		hl(KindCapture, "Captured Bob III from Baron Bob", 1000),
		hl(KindKill, "Destroyed Raider Rick's ship", 1500),
		hl(KindCapture, "Captured Bob Prime from Baron Bob", 2229),
		hl(KindClaim, "Claimed the planet Home", 0),
		hl(KindKill, "Destroyed Pirate Pete's ship", 2000), // Pete again: not twice
	}
	places := map[string]int{"zed": 1, "raider rick": 2, "baron bob": 3, "pirate pete": 5}
	var got []string
	for _, h := range Best(hs, dayOf, 4, places) {
		got = append(got, h.Text)
	}
	// Pete (2,820 x 1.2) and Rick (1,500 x 1.5) over Carl; Ferrengal and
	// Bob Prime (2,229 x 1.33) over Bob III; shown in game order.
	want := []string{"Destroyed Pirate Pete's ship", "Captured Ferrengal from The Ferrengi",
		"Destroyed Raider Rick's ship", "Captured Bob Prime from Baron Bob"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("best = %q, want %q", got, want)
	}
}
