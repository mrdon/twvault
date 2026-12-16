package victory_test

import (
	"context"
	"fmt"
	"reflect"
	"testing"

	"github.com/mrdon/twvault/internal/tw103d/census"
	"github.com/mrdon/twvault/twmp/internal/victory"
)

// expRace is experience to 1,000 (held at a census) and money to
// 1,000,000,000: two wins, so the race has a tab for each.
func expRace() victory.Rules {
	return victory.Rules{Days: 30, Targets: []victory.Target{{Win: victory.Experience, Amount: 1000},
		{Win: victory.Money, Amount: 1_000_000_000}}}
}

// raceCensus is g's census on day with a's and the rival's experience.
func (g *statsGame) raceCensus(day int, a, rival int64) (*census.Census, []census.Record) {
	c, recs := g.census(day, a, map[int]int{3: 2, 4: 4}, nil)
	c.Players[2].Experience = rival
	return c, recs
}

func (g *statsGame) finish() *victory.Finish {
	g.t.Helper()
	ctx := context.Background()
	res, err := victory.GameResult(ctx, g.pool, g.id)
	if err != nil || res == nil {
		g.t.Fatalf("result %+v %v", res, err)
	}
	rules := expRace()
	f, err := victory.FinishOf(ctx, g.pool, g.id, &rules, res)
	if err != nil {
		g.t.Fatal(err)
	}
	return f
}

// A rival wins: it heads the podium, the race shows each day's share
// toward any win and toward each, the Daily Log's warning is marked on
// its day, and the win's day is the chart's rule.
func TestFinishRivalWins(t *testing.T) {
	g := newStatsGameWith(t, expRace())
	g.save(1)
	g.counted(g.raceCensus(100, 300, 200))
	g.counted(g.raceCensus(100, 320, 210)) // a day's numbers are its last census's
	g.save(2)
	g.counted(g.raceCensus(101, 800, 500)) // a passes 75%: warned
	g.save(3)
	g.counted(g.raceCensus(102, 900, 1200)) // the rival wins
	f := g.finish()

	r := f.Race
	if r == nil || r.Last != 3 || r.EndDay != 3 || r.EndLabel != g.rival+" wins, day 3" {
		t.Fatalf("race %+v", r)
	}
	var keys []string
	for _, v := range r.Views {
		keys = append(keys, v.Key)
	}
	if !reflect.DeepEqual(keys, []string{"best", "experience", "money", "time"}) {
		t.Errorf("views %v", keys)
	}
	// Traders as the stats list them: a, b, the rival.
	if want := [][]int{{32, 80, 90}, {0, 0, 0}, {21, 50, 100}}; !reflect.DeepEqual(r.Views[0].Values, want) {
		t.Errorf("best %v, want %v", r.Views[0].Values, want)
	}
	if want := [][]int{{0, 0, 0}, {0, 0, 0}, {0, 0, 0}}; !reflect.DeepEqual(r.Views[2].Values, want) {
		t.Errorf("money %v", r.Views[2].Values)
	}
	if len(r.Events) != 1 || r.Events[0].Trader != 0 || r.Events[0].Day != 2 || r.Events[0].Win != "experience" ||
		r.Events[0].Label != g.a+" nears Most experience" || r.Events[0].Text == "" {
		t.Errorf("events %+v", r.Events)
	}

	if len(f.Podium) != 3 {
		t.Fatalf("podium %+v", f.Podium)
	}
	w, second, third := f.Podium[0], f.Podium[1], f.Podium[2]
	if w.Name != g.rival || !w.Rival || !w.Won || w.Ahead || w.Pct != 100 || w.Preset != "trader" ||
		w.Colour != 2 || w.Hex != victory.TraderColour(2) || w.Place != 1 || w.Initial != "R" {
		t.Errorf("winner %+v", w)
	}
	if second.Name != g.a || second.Won || second.Pct != 90 || second.WinLabel != "Most experience" ||
		!reflect.DeepEqual(second.Citadels, []int{4, 2}) || second.Planets != 2 || second.Worth != 1700 ||
		second.Colour != 0 || second.Place != 2 {
		t.Errorf("second %+v", second)
	}
	if third.Name != g.b || third.Place != 3 || third.Citadels != nil {
		t.Errorf("third %+v", third)
	}
	if f.DayOf(t0) != 1 {
		t.Errorf("a moment before the first census counts on day %d", f.DayOf(t0))
	}
}

// Settled at the end date: the leader finishes ahead (not won), then
// the furthest toward any win, a tie going to the richer.
func TestFinishSettled(t *testing.T) {
	rules := victory.Rules{Days: 30, Targets: []victory.Target{{Win: victory.Experience, Amount: 1000}}}
	g, p := newGame(t, rules, 2)
	g.addRival(0, "Oro")
	a, b := g.h[p[0]], g.h[p[1]]
	g.count(p[0], t0, map[string]trader{a: {exp: 500, credits: 10}, b: {exp: 500, credits: 900}, "Oro": {exp: 800}})
	ctx := context.Background()
	if _, err := g.pool.Exec(ctx, `UPDATE universes SET days_played = 30, last_day = current_date - 1,
		last_day_ends = now() - interval '1 minute' WHERE id = $1`, g.id); err != nil {
		t.Fatal(err)
	}
	if _, err := g.ref.Settle(ctx, t0.AddDate(1, 0, 0)); err != nil {
		t.Fatal(err)
	}
	res, err := victory.GameResult(ctx, g.pool, g.id)
	if err != nil || res == nil || res.How != "won" || res.Win != "time" || res.Winner != "Oro" {
		t.Fatalf("result %+v %v", res, err)
	}
	f, err := victory.FinishOf(ctx, g.pool, g.id, &rules, res)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, pl := range f.Podium {
		names = append(names, pl.Name)
	}
	if !reflect.DeepEqual(names, []string{"Oro", b, a}) {
		t.Fatalf("podium %v", names)
	}
	// Time wins on score (Oro 8; 5 each for the players, the richer
	// first).
	if w := f.Podium[0]; !w.Won || w.Ahead || !w.Timed || w.Score != 8 || w.Pct != 100 {
		t.Errorf("leader %+v", w)
	}
	if s := f.Podium[1]; s.Score != 5 || s.Pct != 62 || !s.Timed {
		t.Errorf("second %+v", s)
	}
	// One win on, and Time: the race's views are it and the score.
	if f.Race == nil || len(f.Race.Views) != 2 || f.Race.Views[0].Title != "Most experience" ||
		f.Race.Views[1].Key != "time" || !f.Race.Views[1].Raw || f.Race.EndLabel != "Oro wins, day 1" {
		t.Errorf("race %+v", f.Race)
	}
	// The exact score table, with its parts.
	if sc := f.Scores; sc == nil || !sc.Exact || len(sc.Rows) != 3 || sc.Rows[0].Name != "Oro" || sc.Rows[0].Score != 8 ||
		sc.Rows[1].Name != b || len(sc.Rows[0].Parts) != len(victory.ScoreParts()) {
		t.Errorf("scores %+v", f.Scores)
	}
}

// No result yet: nothing to show.
func TestFinishNeedsAResult(t *testing.T) {
	g := newStatsGameWith(t, expRace())
	rules := expRace()
	if f, err := victory.FinishOf(context.Background(), g.pool, g.id, &rules, nil); f != nil || err != nil {
		t.Errorf("finish %+v %v", f, err)
	}
}

// A census kept before shares were (no prog) is measured again from
// its numbers: experience and citadels as counted, fighters at the
// trader's average a sector.
func TestRaceFromOlderHistory(t *testing.T) {
	rules := victory.Rules{Days: 30, Targets: []victory.Target{{Win: victory.Experience, Amount: 1000},
		{Win: victory.Area, Amount: 1, Fighters: 50}, {Win: victory.Bases, Amount: 2, Level: 4}}}
	g := newStatsGameWith(t, rules)
	g.save(1)
	terr := "["
	for s := 1; s <= 12; s++ {
		if s > 1 {
			terr += ","
		}
		terr += fmt.Sprintf("[%d,2]", s)
	}
	terr += "]"
	g.exec(`INSERT INTO census_history (universe_id, seq, game_date, backfilled, traders, territory)
		VALUES ($1, 1, 100, true, $2, $3)`, fmt.Sprintf(`[{"i":2,"name":%q,"exp":500,"worth":0,"figs":600,
		"held":12,"planets":[[1,10,2]],"blown":0}]`, g.a), terr)
	g.exec(`INSERT INTO game_results (universe_id, winner_id, win, how, text) VALUES ($1, $2, 'experience', 'won', 'won')`, g.ids[0])
	res, err := victory.GameResult(context.Background(), g.pool, g.id)
	if err != nil {
		t.Fatal(err)
	}
	f, err := victory.FinishOf(context.Background(), g.pool, g.id, &rules, res)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]int{}
	for _, v := range f.Race.Views {
		got[v.Key] = v.Values[0][0]
	}
	// The score: 5 for experience, 50 a planet, 50 for its level 2
	// citadel, 2 for each of 12 sectors.
	if want := map[string]int{"best": 100, "experience": 50, "area": 100, "bases": 25, "time": 129}; !reflect.DeepEqual(got, want) {
		t.Errorf("shares %v, want %v", got, want)
	}
	if f.Podium != nil {
		t.Errorf("a result without the endings' facts has a podium: %+v", f.Podium)
	}
}
