package world

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/events"
)

// A trader stopped twice by Zed's 50 toll fighters in 546 (captured,
// registered 1.03d) knows the toll: 250 to enter, and the sector isn't
// walled off.
func TestTollFromTheDay(t *testing.T) {
	w := replay(t, "day_toll_passer.jsonl")
	if got := w.Toll(546); got != 250 {
		t.Errorf("toll in 546 is %d, want 250", got)
	}
	if w.Unsafe(546) {
		t.Error("toll fighters walled 546 off")
	}
	if w.Toll(7) != 0 {
		t.Errorf("toll in 7 is %d, want none", w.Toll(7))
	}
	// It paid twice: the day's tolls in 546.
	if got := w.TollsPaid[546]; got != 500 {
		t.Errorf("tolls paid in 546 today: %d, want 500", got)
	}
}

// Zed's listing the next day (captured) shows the 500 its fighters in
// 546 took; dropping the same 50 there collects them, and the listing
// after shows none.
func TestTollsListedAndCollected(t *testing.T) {
	w := New()
	w.Claim(546, 50)
	replayUntil(t, w, "day_toll_owner.jsonl", events.TypeDeploy)
	if got := w.Uncollected(546); got != 500 || !slices.Equal(w.TollSectors(), []int{546}) {
		t.Errorf("546 holds %d in tolls (sectors %v), want 500", got, w.TollSectors())
	}
	w = replay(t, "day_toll_owner.jsonl")
	if got := w.Uncollected(546); got != 0 {
		t.Errorf("546 still holds %d after the deploy", got)
	}
}

// tollMap is 1-2-3-4 with a way round 1-5-6-7-4, and 10-11-13 beside
// 10-12-13, both shortest.
func tollMap() *World {
	w := New()
	for s, warps := range map[int][]int{1: {2, 5}, 2: {1, 3}, 3: {2, 4}, 4: {3, 7}, 5: {1, 6}, 6: {5, 7}, 7: {6, 4},
		10: {11, 12}, 11: {10, 13}, 12: {10, 13}, 13: {11, 12}} {
		w.Sectors[s] = &events.Sector{SectorView: events.SectorView{Sector: s}, Warps: warps}
	}
	w.Guards = map[int]Guard{2: {Owner: "Zed", Count: 50, Mode: "toll"}, 11: {Owner: "Zed", Count: 50, Mode: "toll"},
		6: {Owner: "Zed", Count: 50, Mode: "defensive"}}
	return w
}

func TestDetour(t *testing.T) {
	w := tollMap()
	w.Here = 1
	if p, d := w.Detour(4, 100, 100, 3); !slices.Equal(p, []int{5, 6, 7, 4}) || d != 3 {
		t.Errorf("cheap moves: detour %v (fewest %d), want 5 6 7 4 of 3", p, d)
	}
	if p, _ := w.Detour(4, 100, 100, 0); p != nil {
		t.Errorf("no moves to spare: detour %v", p)
	}
	if p, _ := w.Detour(4, 400, 100, 3); p != nil {
		t.Errorf("moves worth more than the toll: detour %v", p)
	}
	w.Here = 10
	if p, _ := w.Detour(13, 400, 100, 0); !slices.Equal(p, []int{12, 13}) {
		t.Errorf("two shortest courses, one tolled: detour %v, want 12 13", p)
	}
	if r := w.Routes(10, 400, 100)[13]; r != (Route{Moves: 2}) {
		t.Errorf("route to 13: %+v", r)
	}
}

// replayUntil feeds a captured stream to w up to the first event of
// type stop.
func replayUntil(t *testing.T, w *World, name, stop string) {
	t.Helper()
	f, err := os.Open(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 4<<20)
	for sc.Scan() {
		var h struct {
			Type string `json:"type"`
		}
		if err := json.Unmarshal(sc.Bytes(), &h); err != nil {
			t.Fatal(err)
		}
		if h.Type == stop {
			return
		}
		w.Apply(h.Type, sc.Bytes())
	}
}

// Tolls are logged by stack over the days, and the realm's share of
// the map is what the rival saw of others' toll fighters.
func TestTollLog(t *testing.T) {
	w := tollMap()
	for _, d := range []string{"2026-12-01", "2026-12-01", "2026-12-02", "2026-12-04"} {
		day, _ := time.Parse(time.DateOnly, d)
		w.Date = day
		w.noteToll(2, 250)
	}
	if paid, days := w.DailyToll(2); paid != 333 || days != 3 {
		t.Errorf("2: %d a day for %d days, want 333 for 3", paid, days)
	}
	w.ForgetToll(2)
	if paid, days := w.DailyToll(2); paid != 0 || days != 0 {
		t.Errorf("2 forgotten: %d a day for %d days", paid, days)
	}
	// 2 and 11 of 11 sectors seen hold toll fighters.
	if got := w.TollShare(); got != 18 {
		t.Errorf("toll share %d%%, want 18", got)
	}
}
