package victory

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mrdon/twvault/twmp/internal/users"
)

// The end-of-game stats page's data (docs/victories.md, "Stats"), Civ V
// style: every trader, day by day, from the census history on the
// game's timeline (stats_history.go, stats_lineage.go). It shows every
// trader's numbers and where their fighters stood, which the game hides
// while it runs, so the page shows it only once the game is over (the
// web app's statsVisible); never while it is live.
//
// A day is a game date with a census, numbered in order, as days
// played counts the dates with a saved call; each day shows its last
// census.

// Trader colours, in the order traders are listed (TraderOrder): the
// podium, the charts and the map use the same, so a trader is one
// colour everywhere. Checked for contrast on the site's panel (#0f1320);
// past the eighth they repeat.
var traderColours = []string{"#ff5a5a", "#3aa8e0", "#c49010", "#4cc38a", "#b07cff", "#ff8fc8", "#e07b39", "#9aa3b8"}

// TraderColour is the colour of the trader at place i of the game's
// list (TraderOrder).
func TraderColour(i int) string {
	return traderColours[((i%len(traderColours))+len(traderColours))%len(traderColours)]
}

// TraderName is a trader of the game as lists show them.
type TraderName struct {
	Name  string `json:"name"`
	Rival bool   `json:"rival,omitempty"`
}

// TraderOrder is the game's traders in their stable order, for colours
// (TraderColour): members as they joined, then the rivals by slot.
func TraderOrder(ctx context.Context, db users.DB, universeID string) ([]TraderName, error) {
	rows, err := db.Query(ctx, `SELECT name, rival FROM (
			SELECT m.trader_name AS name, false AS rival, m.joined_at AS at, 0 AS slot, m.user_id::text AS uid
			FROM universe_members m WHERE m.universe_id = $1 AND coalesce(m.trader_name, '') <> ''
			UNION ALL
			SELECT r.name, true, NULL, r.slot, '' FROM universe_rivals r WHERE r.universe_id = $1) t
		ORDER BY rival, at, uid, slot`, universeID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (TraderName, error) {
		var t TraderName
		err := r.Scan(&t.Name, &t.Rival)
		return t, err
	})
}

// Stats is the page's data, sent to its script as JSON.
type Stats struct {
	// Days is the charts' x axis: the game's length, or its last day if
	// later (no end date, or play went on).
	Days int `json:"days"`
	// Last is the last day with a census; EndDay the day the game was
	// decided, marked with EndLabel.
	Last     int          `json:"last"`
	EndDay   int          `json:"end_day"`
	EndLabel string       `json:"end_label"`
	Traders  []StatTrader `json:"traders"`
	Charts   []Chart      `json:"charts"`
	Map      *MapStats    `json:"map,omitempty"`
	// Owners is each day's territory: [sector, trader, sector, trader,
	// ...], the trader by Traders' index.
	Owners [][]int `json:"owners"`
	// At is when each day's census was taken.
	At []time.Time `json:"-"`
	// scoreIn is what each trader's score counted each day:
	// scoreIn[t][d] is trader t's on day d+1.
	scoreIn [][]ScoreInput
}

// StatTrader is one line of the charts.
type StatTrader struct {
	Name   string `json:"name"`
	Colour string `json:"color"`
	Rival  bool   `json:"rival,omitempty"`
}

// Chart is one small multiple: Values[t][d] is trader t's on day d+1.
type Chart struct {
	Key    string    `json:"key"`
	Title  string    `json:"title"`
	Hint   string    `json:"hint"`
	Step   bool      `json:"step,omitempty"`  // a count, drawn as steps
	Money  bool      `json:"money,omitempty"` // shown in millions
	Values [][]int64 `json:"values"`
}

// statRow is a census history row as the page reads it.
type statRow struct {
	seq     int
	date    int
	at      time.Time
	traders []histTrader
	terr    [][2]int
}

// StatsOf builds game universeID's stats, ruled by r and ended by res
// (nil: not decided). Ready them first (ReadyStats).
func StatsOf(ctx context.Context, db users.DB, universeID string, r *Rules, res *Result) (*Stats, error) {
	tl, err := historyRows(ctx, db, universeID)
	if err != nil {
		return nil, err
	}
	order, err := TraderOrder(ctx, db, universeID)
	if err != nil {
		return nil, err
	}
	st := build(tl, order)
	st.mark(r, res)
	st.hints(r)
	var mj []byte
	err = db.QueryRow(ctx, `SELECT map FROM game_stats_maps WHERE universe_id = $1 AND map IS NOT NULL`,
		universeID).Scan(&mj)
	if err == nil {
		var m MapStats
		if json.Unmarshal(mj, &m) == nil {
			st.Map = &m
		}
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	return st, nil
}

// historyRows are the game's census history rows on its current
// timeline, in order.
func historyRows(ctx context.Context, db users.DB, universeID string) ([]statRow, error) {
	sr, err := loadSaveRows(ctx, db, universeID)
	if err != nil {
		return nil, err
	}
	// A backfilled row was taken when the stats were first viewed, after
	// the game: its day ended when its save was made (or, for a save
	// older than the snapshot table's rows, the last call before it
	// ended), which is what dates moments and bulletins (DayAt).
	rows, err := db.Query(ctx, `SELECT h.seq, h.game_date, CASE WHEN h.backfilled THEN coalesce(
			(SELECT s.saved_at FROM universe_snapshots s WHERE s.universe_id = h.universe_id AND s.seq = h.seq),
			(SELECT max(r.ended_at) FROM turn_recordings r WHERE r.universe_id = h.universe_id AND r.snapshot_seq <= h.seq),
			h.taken_at) ELSE h.taken_at END, h.traders, h.territory
		FROM census_history h WHERE h.universe_id = $1 ORDER BY h.seq, h.taken_at, h.id`, universeID)
	if err != nil {
		return nil, err
	}
	all, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (statRow, error) {
		var s statRow
		var tj, ej []byte
		if err := r.Scan(&s.seq, &s.date, &s.at, &tj, &ej); err != nil {
			return s, err
		}
		if err := json.Unmarshal(tj, &s.traders); err != nil {
			return s, err
		}
		return s, json.Unmarshal(ej, &s.terr)
	})
	if err != nil {
		return nil, err
	}
	var seqs []int
	for _, s := range all {
		seqs = append(seqs, s.seq)
	}
	on := map[int]bool{}
	for _, s := range timeline(sr.current, sr.known(seqs...), sr.from) {
		on[s] = true
	}
	var tl []statRow
	for _, s := range all {
		if on[s.seq] {
			tl = append(tl, s)
		}
	}
	return tl, nil
}

// mark sets the x axis's length and the day the game was decided, by
// rules r and result res (nil: not decided).
func (st *Stats) mark(r *Rules, res *Result) {
	st.Days = st.Last
	if r != nil && !r.Endless {
		st.Days = max(r.Days, st.Last)
	}
	st.EndDay = st.Last
	if res != nil {
		for i, x := range st.At {
			if !x.After(res.At) {
				st.EndDay = i + 1
			}
		}
		if res.How == "won" && res.Winner != "" {
			st.EndLabel = fmt.Sprintf("%s wins, day %d", res.Winner, st.EndDay)
		} else {
			st.EndLabel = fmt.Sprintf("Game ends, day %d", st.EndDay)
		}
	}
}

// chart keys, in the page's order.
var chartKeys = []struct {
	key, title, hint string
	step, money      bool
}{
	{"experience", "Experience", "Experience points, as the game's rankings count them.", false, false},
	{"alignment", "Alignment", "Good above the line, evil below.", false, false},
	{"worth", "Net worth", "Credits aboard, in the bank and in citadel treasuries.", false, true},
	{"fighters", "Fighters deployed", "Fighters left guarding sectors, all modes.", false, false},
	{"sectors", "Sectors held", "Sectors with the trader's fighters, out of 1,000.", false, false},
	{"planets", "Planets owned", "Planets the trader owns; a corporation's count for nobody.", true, false},
	{"citadels", "Planets with citadels", "Planets the trader owns with a citadel, any level.", true, false},
	{"created", "Planets created", "Planets first seen at a census as the trader's, all game.", true, false},
	{"kills", "Ships destroyed", "Other traders' ships the trader destroyed, all game.", true, false},
	{"deaths", "Times destroyed", "The trader's own ship destroyed, all game.", true, false},
}

// build lays the timeline's rows out by day for traders in order (any
// trader the history holds who isn't listed comes after).
func build(tl []statRow, order []TraderName) *Stats {
	st := &Stats{Owners: [][]int{}}
	idx := map[string]int{} // lower-case name -> Traders index
	add := func(name string, rival bool) int {
		k := strings.ToLower(name)
		if i, ok := idx[k]; ok {
			return i
		}
		i := len(st.Traders)
		idx[k] = i
		st.Traders = append(st.Traders, StatTrader{Name: name, Colour: TraderColour(i), Rival: rival})
		return i
	}
	inHistory := map[string]bool{}
	for _, row := range tl {
		for _, t := range row.traders {
			inHistory[strings.ToLower(t.Name)] = true
		}
	}
	for _, t := range order {
		if inHistory[strings.ToLower(t.Name)] {
			add(t.Name, t.Rival)
		}
	}
	for _, row := range tl {
		for _, t := range row.traders {
			add(t.Name, false)
		}
	}
	n := len(st.Traders)
	vals := make([][][]int64, len(chartKeys))
	for c := range vals {
		vals[c] = make([][]int64, n)
	}
	// Running counts over every census on the timeline, not just each
	// day's last: a kill or a new planet between two days still counts.
	cur := make([][]int64, len(chartKeys))
	for c := range cur {
		cur[c] = make([]int64, n)
	}
	levels := make([]int64, n)    // citadel levels summed, at the latest census
	colonists := make([]int64, n) // on their planets, in 1,000s, at the latest census
	strong := make([]int64, n)    // sectors with ScoreFighters, at the latest census
	aliens := make([]int64, n)    // alien ships destroyed so far (scoreTraders)
	st.scoreIn = make([][]ScoreInput, n)
	seen := map[[2]int]bool{} // planets seen: [number, sector]
	blown := map[int]int{}    // record number -> times destroyed at the last census
	byRecord := map[int]int{} // record number -> Traders index, at this census
	for i, row := range tl {
		clear(byRecord)
		for _, t := range row.traders {
			byRecord[t.Index] = idx[strings.ToLower(t.Name)]
		}
		for _, t := range row.traders {
			k := idx[strings.ToLower(t.Name)]
			cits := int64(0)
			levels[k], colonists[k], strong[k], aliens[k] = 0, t.Colonists, int64(t.strong()), t.Aliens
			for _, p := range t.Planets {
				levels[k] += int64(p[2])
				if p[2] > 0 {
					cits++
				}
				if key := [2]int{p[0], p[1]}; !seen[key] {
					seen[key] = true
					cur[7][k]++
				}
			}
			if was, ok := blown[t.Index]; ok && t.BlownUp > was && t.KilledBy > 0 && t.KilledBy != t.Index {
				if killer, ok := byRecord[t.KilledBy]; ok {
					cur[8][killer] += int64(t.BlownUp - was)
				}
			}
			blown[t.Index] = t.BlownUp
			for c, v := range []int64{t.Exp, int64(t.Align), t.Worth, t.Figs, int64(t.Held), int64(len(t.Planets)), cits} {
				cur[c][k] = v
			}
			cur[9][k] = int64(t.BlownUp)
		}
		// A day's numbers are its last census's.
		if i+1 < len(tl) && tl[i+1].date == row.date {
			continue
		}
		for c := range vals {
			for k := range n {
				vals[c][k] = append(vals[c][k], cur[c][k])
			}
		}
		for k := range n {
			st.scoreIn[k] = append(st.scoreIn[k], ScoreInput{Experience: cur[0][k], Worth: cur[2][k],
				Colonists: colonists[k], Citadels: levels[k], Sectors: strong[k], Kills: cur[8][k], Aliens: aliens[k]})
		}
		owners := make([]int, 0, 2*len(row.terr))
		for _, o := range row.terr {
			if k, ok := byRecord[o[1]]; ok {
				owners = append(owners, o[0], k)
			}
		}
		st.Owners = append(st.Owners, owners)
		st.At = append(st.At, row.at)
	}
	st.Last = len(st.Owners)
	var end []string
	if len(tl) > 0 {
		for _, t := range tl[len(tl)-1].traders {
			var lv []int
			for _, p := range t.Planets {
				if p[2] > 0 {
					lv = append(lv, p[2])
				}
			}
			if len(lv) == 0 {
				continue
			}
			slices.Sort(lv)
			slices.Reverse(lv)
			ls := make([]string, len(lv))
			for i, l := range lv {
				ls[i] = fmt.Sprintf("L%d", l)
			}
			end = append(end, st.Traders[idx[strings.ToLower(t.Name)]].Name+" "+strings.Join(ls, ", "))
		}
	}
	// The score comes first, as Civ V's does.
	score := Chart{Key: "score", Title: "Score", Hint: scoreHint(), Values: make([][]int64, n)}
	for k := range n {
		score.Values[k] = []int64{}
		for _, in := range st.scoreIn[k] {
			score.Values[k] = append(score.Values[k], ScoreOf(in).Total)
		}
	}
	st.Charts = append(st.Charts, score)
	for c, ck := range chartKeys {
		ch := Chart{Key: ck.key, Title: ck.title, Hint: ck.hint, Step: ck.step, Money: ck.money, Values: vals[c]}
		if ck.key == "citadels" && len(end) > 0 {
			ch.Hint = "At the end: " + strings.Join(end, "; ") + "."
		}
		st.Charts = append(st.Charts, ch)
	}
	return st
}

// scoreHint is the score chart's hint: how it counts.
func scoreHint() string {
	var parts []string
	for _, p := range ScoreParts() {
		parts = append(parts, strings.ToLower(p.Label)+" "+p.Rule)
	}
	return "Points for " + strings.Join(parts, ", ") + "."
}

// hints adds the rules to the charts they bear on, and the citadels at
// the end.
func (st *Stats) hints(r *Rules) {
	win := map[string]Win{"experience": Experience, "worth": Money, "sectors": Area, "citadels": Bases}
	for i := range st.Charts {
		c := &st.Charts[i]
		if c.Key == "score" && r != nil && r.Timed() {
			c.Hint += " Time: the highest score after " + days(r.Days) + " wins."
		}
		if w, ok := win[c.Key]; ok && r != nil {
			if t, on := r.Target(w); on {
				c.Hint += " " + w.Label() + ": " + Describe(t) + "."
			}
		}
	}
}
