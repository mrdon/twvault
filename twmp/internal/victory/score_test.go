package victory_test

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/mrdon/twvault/twmp/internal/victory"
)

// The score counts the census's parts by the weights' table.
func TestScoreFromCensusParts(t *testing.T) {
	s := victory.ScoreOf(victory.ScoreInput{Experience: 12_345, Worth: 3_609_999, Colonists: 3_010, Citadels: 7,
		Sectors: 40, Kills: 2})
	want := map[string]int64{"experience": 123, "worth": 360, "colonists": 120, "citadels": 700, "sectors": 80,
		"capitals": 0, "kills": 200, "aliens": 0}
	if !reflect.DeepEqual(s.Parts, want) || s.Total != 1583 {
		t.Errorf("score %+v", s)
	}
	if len(victory.ScoreParts()) != len(want) {
		t.Errorf("parts %+v", victory.ScoreParts())
	}
}

// The public score is each day's last census, published when the next
// day begins: a change during the day isn't seen until then, and
// totals show without their parts.
func TestScorePublishedDaily(t *testing.T) {
	g := newStatsGameWith(t, expRace())
	ctx := context.Background()
	scores := func() *victory.ScoreTable {
		t.Helper()
		s, err := victory.PublicScores(ctx, g.pool, g.id)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	g.save(1)
	// a: a planet with a level 2 citadel (200) and experience.
	g.counted(g.census(100, 1000, map[int]int{3: 2}, nil)) // 210
	if s := scores(); s != nil {
		t.Fatalf("published during day 1: %+v", s)
	}
	g.counted(g.census(100, 7049, map[int]int{3: 2}, nil)) // 270: the day's last
	if s := scores(); s != nil {
		t.Fatalf("published during day 1: %+v", s)
	}
	g.save(2)
	g.counted(g.census(101, 30_000, map[int]int{3: 2}, nil))
	s := scores()
	if s == nil || s.Day != 1 || s.Exact || s.Parts != nil || len(s.Rows) != 3 {
		t.Fatalf("day 1: %+v", s)
	}
	if r := s.Rows[0]; r.Name != g.a || r.Score != 270 || r.Rank != 1 || r.Parts != nil {
		t.Errorf("leader %+v", r)
	}
	// The rival's 35 (its small stack holds no sector), then b's 0.
	if s.Rows[1].Rank != 2 || s.Rows[2].Rank != 3 || s.Rows[1].Score != 35 || s.Rows[2].Score != 0 {
		t.Errorf("the rest %+v", s.Rows[1:])
	}
	// Day 2 goes on: still day 1's.
	g.counted(g.census(101, 31_000, map[int]int{3: 2}, nil))
	if s := scores(); s.Day != 1 || s.Rows[0].Score != 270 {
		t.Errorf("mid-day 2: %+v", s)
	}
	// The member's Time line reads the same: their score and place, and
	// the days left, today counted.
	m, err := victory.MineOf(ctx, g.pool, g.id, g.ids[0], &victory.Rules{Days: 30, Targets: expRace().Targets}, 25)
	if err != nil {
		t.Fatal(err)
	}
	if w := m.Wins[0]; w.Label != "Time" || !w.Score || w.Now != "score 270 · #1" || w.Held != "6 days left" ||
		w.Target != "the highest score after 30 days" {
		t.Errorf("time line %+v", w)
	}
	m, _ = victory.MineOf(ctx, g.pool, g.id, g.ids[1], &victory.Rules{Days: 30, Endless: true}, 30)
	if len(m.Wins) != 0 {
		t.Errorf("no Time, no line: %+v", m.Wins)
	}
}

// The stats list the score first, by day.
func TestStatsScoreFirst(t *testing.T) {
	g := newStatsGame(t)
	g.save(1)
	g.counted(g.census(100, 1000, map[int]int{3: 2}, map[int]int{21: 60}))
	g.save(2)
	g.counted(g.census(101, 2000, map[int]int{3: 3}, map[int]int{21: 60, 22: 5}))
	st := g.stats()
	if st.Charts[0].Key != "score" || st.Charts[0].Title != "Score" || !strings.Contains(st.Charts[0].Hint, "100 each") {
		t.Fatalf("first chart %+v", st.Charts[0])
	}
	// a: experience 10, then 20; a planet at level 2, then 3 (100
	// each); 1 sector held, then still 1 (2 each: 5 fighters hold none).
	if got := series(st, "score")[0]; !reflect.DeepEqual(got, []int64{212, 322}) {
		t.Errorf("a's score %v", got)
	}
}

// The Daily Log counts the last days down: 5 left, then the last day,
// each told once, only with Time on.
func TestDaysLeftBulletins(t *testing.T) {
	g, p := newGame(t, money(100_000_000), 1)
	ctx := context.Background()
	at := func(played int) {
		t.Helper()
		if _, err := g.pool.Exec(ctx, `UPDATE universes SET days_played = $2 WHERE id = $1`, g.id, played); err != nil {
			t.Fatal(err)
		}
		g.count(p[0], t0, map[string]trader{g.h[p[0]]: {credits: 10}})
	}
	var told []string
	list := func() []string {
		told = nil
		for _, b := range g.bulletins() {
			if b.Kind == victory.DaysLeftKind {
				told = append([]string{b.Text}, told...)
			}
		}
		return told
	}
	at(20)
	at(26)
	at(26)
	at(29)
	at(30)
	at(30)
	if got := list(); !reflect.DeepEqual(got, []string{"5 days remain.", "The last day begins."}) {
		t.Errorf("told %q", got)
	}
	// No end date: no countdown.
	g2, p2 := newGame(t, victory.Rules{Days: 30, Endless: true, Targets: money(100_000_000).Targets}, 1)
	if _, err := g2.pool.Exec(ctx, `UPDATE universes SET days_played = 26 WHERE id = $1`, g2.id); err != nil {
		t.Fatal(err)
	}
	g2.count(p2[0], t0, map[string]trader{g2.h[p2[0]]: {credits: 10}})
	if bs := g2.bulletins(); len(bs) != 0 {
		t.Errorf("endless game told %+v", bs)
	}
}
