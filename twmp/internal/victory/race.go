package victory

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mrdon/twvault/internal/tw103d/census"
	"github.com/mrdon/twvault/twmp/internal/users"
)

// The race, day by day (docs/victories.md, "After the end"): how far
// each trader was toward a win at each day's census, Civ V's replay
// graph, on the game page once the game is over. Like the stats it is
// everyone's census, so it shows only when they do. Shares are the
// referee's own (histTrader.Prog); a census from before they were kept
// is measured again from its numbers (raceShare).

// Race is the race chart's data, sent to its script as JSON.
type Race struct {
	Days     int          `json:"days"`
	Last     int          `json:"last"`
	EndDay   int          `json:"end_day"`
	EndLabel string       `json:"end_label"`
	Traders  []StatTrader `json:"traders"`
	// Views are "best" (toward any win: each trader's best share) and
	// then each win that is on, in the rules' order (only "best", named
	// for the win, when one is on).
	Views  []RaceView  `json:"views"`
	Events []RaceEvent `json:"events"`
}

// RaceView is one tab: Values[t][d] is trader t's percent of the way
// on day d+1, 0 to 100; or, Raw, their score.
type RaceView struct {
	Key    string  `json:"key"`
	Title  string  `json:"title"`
	Raw    bool    `json:"raw,omitempty"`
	Values [][]int `json:"values"`
}

// RaceEvent is a bulletin marked on the chart: what everyone was told
// in the Daily Log, on the day of the census that told it.
type RaceEvent struct {
	Trader int    `json:"t"` // Traders' index
	Day    int    `json:"day"`
	Win    string `json:"win"`
	Label  string `json:"label"` // short, for the chart
	Text   string `json:"text"`  // the bulletin, for its tooltip
}

// raceKinds are the bulletins marked: the win itself is the chart's
// "won on day N" rule, and the settling is the end.
var raceKinds = []string{Warn, Complete, Surge, AlsoWonKind}

// raceOf lays the timeline's rows out as the race for rules r, with
// st's traders and days (build); nil when no win is on.
func raceOf(tl []statRow, st *Stats, r *Rules) *Race {
	if r == nil || len(r.Targets) == 0 && !r.Timed() {
		return nil
	}
	race := &Race{Days: st.Days, Last: st.Last, EndDay: st.EndDay, EndLabel: st.EndLabel, Traders: st.Traders,
		Events: []RaceEvent{}}
	idx := map[string]int{}
	for i, t := range st.Traders {
		idx[strings.ToLower(t.Name)] = i
	}
	n := len(st.Traders)
	cur := make([][]float64, len(r.Targets)) // [win][trader] at the latest census
	vals := make([][][]int, len(r.Targets))
	for w := range cur {
		cur[w] = make([]float64, n)
		vals[w] = make([][]int, n)
	}
	for i, row := range tl {
		for _, h := range row.traders {
			k, ok := idx[strings.ToLower(h.Name)]
			if !ok {
				continue
			}
			for w, t := range r.Targets {
				share, ok := h.Prog[t.Win]
				if !ok {
					share = raceShare(t, h, row.terr)
				}
				cur[w][k] = share
			}
		}
		// A day's numbers are its last census's, as the stats' are.
		if i+1 < len(tl) && tl[i+1].date == row.date {
			continue
		}
		for w := range cur {
			for k := range n {
				vals[w][k] = append(vals[w][k], pct(cur[w][k]))
			}
		}
	}
	defer func() {
		// With Time on, the score is a race too: Civ V's score graph.
		if r.Timed() {
			sv := RaceView{Key: string(Time), Title: "Score", Raw: true, Values: make([][]int, n)}
			for k := range n {
				sv.Values[k] = []int{}
				for _, in := range st.scoreIn[k] {
					sv.Values[k] = append(sv.Values[k], int(ScoreOf(in).Total))
				}
			}
			race.Views = append(race.Views, sv)
		}
	}()
	if len(r.Targets) == 0 {
		return race
	}
	best := RaceView{Key: "best", Title: "Toward any win", Values: make([][]int, n)}
	for k := range n {
		best.Values[k] = make([]int, st.Last)
		for d := range st.Last {
			for w := range vals {
				best.Values[k][d] = max(best.Values[k][d], vals[w][k][d])
			}
		}
	}
	race.Views = append(race.Views, best)
	if len(r.Targets) == 1 {
		race.Views[0].Title = r.Targets[0].Win.Label()
		return race // the best is the only win's
	}
	for w, t := range r.Targets {
		race.Views = append(race.Views, RaceView{Key: string(t.Win), Title: t.Win.Label(), Values: vals[w]})
	}
	return race
}

// pct is a share as whole percent of the way, 0 to 100.
func pct(share float64) int { return int(min(max(share, 0), 1) * 100) }

// raceShare measures a history row that predates kept shares, from what
// it holds: experience, net worth and citadels are as the referee
// counted them; fighters per sector weren't kept, so each sector the
// trader held is taken to hold their average (an estimate, for the
// area win only).
func raceShare(t Target, h histTrader, terr [][2]int) float64 {
	s := Standing{Experience: h.Exp, Credits: h.Worth, Sectors: census.Sectors, Fighters: map[int]int{}}
	for _, p := range h.Planets {
		s.Citadels = append(s.Citadels, p[2])
	}
	if h.Held > 0 {
		each := int(h.Figs / int64(h.Held))
		for _, o := range terr {
			if o[1] == h.Index {
				s.Fighters[o[0]] = each
			}
		}
	}
	return Measure(t, s).Share
}

// raceEvents are the game's bulletins worth marking on race, by the day
// of the census that told them (at: each day's last census).
func raceEvents(ctx context.Context, db users.DB, universeID string, race *Race, at []time.Time) error {
	rows, err := db.Query(ctx, `SELECT b.kind, b.win, b.text, b.created_at, coalesce(m.trader_name, '')
		FROM game_bulletins b LEFT JOIN universe_members m ON m.universe_id = b.universe_id AND m.user_id = b.user_id
		WHERE b.universe_id = $1 AND b.kind = ANY($2) ORDER BY b.created_at, b.id`, universeID, raceKinds)
	if err != nil {
		return err
	}
	type told struct {
		kind, win, text string
		at              time.Time
		who             string
	}
	all, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (told, error) {
		var b told
		err := r.Scan(&b.kind, &b.win, &b.text, &b.at, &b.who)
		return b, err
	})
	if err != nil {
		return err
	}
	// A rival's bulletin has no member: it is the trader it names (the
	// longest name it holds, so "Bob" doesn't take "Baron Bob"'s).
	byLength := make([]int, len(race.Traders))
	for i := range byLength {
		byLength[i] = i
	}
	slices.SortStableFunc(byLength, func(a, b int) int {
		return len(race.Traders[b].Name) - len(race.Traders[a].Name)
	})
	seen := map[[3]any]bool{}
	for _, b := range all {
		t := -1
		for _, i := range byLength {
			name := race.Traders[i].Name
			if b.who != "" && strings.EqualFold(b.who, name) || b.who == "" && strings.Contains(b.text, name) {
				t = i
				break
			}
		}
		day := DayAt(at, b.at)
		if t < 0 || day == 0 {
			continue
		}
		key := [3]any{t, day, b.kind + b.win}
		if seen[key] {
			continue
		}
		seen[key] = true
		race.Events = append(race.Events, RaceEvent{Trader: t, Day: day, Win: b.win, Text: b.text,
			Label: eventLabel(b.kind, Win(b.win), race.Traders[t].Name)})
	}
	return nil
}

// eventLabel is a bulletin's short name on the chart.
func eventLabel(kind string, w Win, who string) string {
	switch kind {
	case Warn:
		return who + " nears " + w.Label()
	case Complete:
		return who + " meets " + w.Label()
	case Surge:
		if w == Experience {
			return who + "'s experience soaring"
		}
		return who + " surges"
	case AlsoWonKind:
		return who + " also meets " + w.Label()
	}
	return who
}

// DayAt is the day (1-based) whose last census, at[day-1], is the first
// at or after t: the day something at t counts on. 0 when t is after
// them all.
func DayAt(at []time.Time, t time.Time) int {
	for i, x := range at {
		if !x.Before(t) {
			return i + 1
		}
	}
	return 0
}
