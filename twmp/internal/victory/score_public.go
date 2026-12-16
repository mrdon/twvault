package victory

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/mrdon/twvault/twmp/internal/users"
)

// The public score (docs/victories.md, "Score"). The census reads
// every trader, so while a game is live nothing from it is shown, but
// for this: each trader's score total, rounded to the nearest 100, as
// of the last census of each game day, published when the next day's
// first census is taken. Total only, daily and rounded, so nobody can
// read a trade, a kill or a planet off it. Once the game is over the
// page shows exact totals and their parts (Stats.ScoreTable).

// ScoreTable is the game page's Score tab.
type ScoreTable struct {
	// Day is the game day it is as of (days with a census, numbered as
	// the stats number them).
	Day int
	// Exact: the game is over, so totals are exact and Parts show.
	Exact bool
	Parts []ScorePart
	Rows  []ScoreRow
}

// ScoreRow is one trader in the table.
type ScoreRow struct {
	Rank  int
	Name  string
	Rival bool
	Score int64
	// Parts are the points of each part (ScoreParts' order), when Exact.
	Parts []int64
}

// published is one trader in a published day.
type published struct {
	Name  string `json:"name"`
	Rival bool   `json:"rival,omitempty"`
	Score int64  `json:"score"`
}

// publishScores publishes the day before the census just recorded, if
// that census began a new day: the day before's last census is then
// known. Each day is published once a timeline (a load may publish it
// again, as it then was).
func publishScores(ctx context.Context, db users.DB, universeID string) error {
	metas, err := historyMetas(ctx, db, universeID)
	if err != nil || len(metas) < 2 {
		return err
	}
	last, prev := metas[len(metas)-1], metas[len(metas)-2]
	if last.date == prev.date {
		return nil
	}
	day := 0
	for i, m := range metas[:len(metas)-1] {
		if i == 0 || m.date != metas[i-1].date {
			day++
		}
	}
	var tj []byte
	if err := db.QueryRow(ctx, `SELECT traders FROM census_history WHERE id = $1`, prev.id).Scan(&tj); err != nil {
		return err
	}
	var ts []histTrader
	if err := json.Unmarshal(tj, &ts); err != nil {
		return err
	}
	rivals, err := rivalNames(ctx, db, universeID)
	if err != nil {
		return err
	}
	out := []published{}
	for _, t := range ts {
		s := ScoreOf(scoreInputOf(t, t.Kills))
		if t.Score != nil {
			s = *t.Score
		}
		out = append(out, published{Name: t.Name, Rival: rivals[strings.ToLower(t.Name)], Score: roundScore(s.Total)})
	}
	_, err = db.Exec(ctx, `INSERT INTO game_scores (universe_id, day, game_date, seq, scores) VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (universe_id, day) DO UPDATE SET game_date = EXCLUDED.game_date, seq = EXCLUDED.seq,
			scores = EXCLUDED.scores, published_at = now()`, universeID, day, prev.date, prev.seq, out)
	return err
}

// rivalNames are the game's rivals, by lower-case name.
func rivalNames(ctx context.Context, db users.DB, universeID string) (map[string]bool, error) {
	rows, err := db.Query(ctx, `SELECT name FROM universe_rivals WHERE universe_id = $1`, universeID)
	if err != nil {
		return nil, err
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	out := map[string]bool{}
	for _, n := range names {
		out[strings.ToLower(n)] = true
	}
	return out, err
}

// PublicScores is the game's latest published score on its current
// timeline: totals only, rounded; nil before any day is published.
func PublicScores(ctx context.Context, db users.DB, universeID string) (*ScoreTable, error) {
	sr, err := loadSaveRows(ctx, db, universeID)
	if err != nil {
		return nil, err
	}
	rows, err := db.Query(ctx, `SELECT day, seq, scores FROM game_scores WHERE universe_id = $1 ORDER BY day`,
		universeID)
	if err != nil {
		return nil, err
	}
	type day struct {
		day, seq int
		scores   []published
	}
	all, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (day, error) {
		var d day
		var raw []byte
		if err := r.Scan(&d.day, &d.seq, &raw); err != nil {
			return d, err
		}
		return d, json.Unmarshal(raw, &d.scores)
	})
	if err != nil {
		return nil, err
	}
	var seqs []int
	for _, d := range all {
		seqs = append(seqs, d.seq)
	}
	on := map[int]bool{}
	for _, s := range timeline(sr.current, sr.known(seqs...), sr.from) {
		on[s] = true
	}
	var latest *day
	for i := range all {
		if on[all[i].seq] {
			latest = &all[i]
		}
	}
	if latest == nil {
		return nil, nil
	}
	t := &ScoreTable{Day: latest.day}
	for _, p := range latest.scores {
		t.Rows = append(t.Rows, ScoreRow{Name: p.Name, Rival: p.Rival, Score: p.Score})
	}
	// Equal rounded scores share a place and go by name: their exact
	// order is the census's.
	slices.SortStableFunc(t.Rows, func(a, b ScoreRow) int {
		if c := cmp.Compare(b.Score, a.Score); c != 0 {
			return c
		}
		return cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	rankRows(t.Rows)
	return t, nil
}

// rank numbers sorted rows, an equal score sharing the place.
func rankRows(rows []ScoreRow) {
	for i := range rows {
		rows[i].Rank = i + 1
		if i > 0 && rows[i].Score == rows[i-1].Score {
			rows[i].Rank = rows[i-1].Rank
		}
	}
}

// ScoreTable is the exact score at the day the game was decided
// (EndDay), with parts: for a game that is over, when every trader's
// census may show. Ties go to the richer, as the Time win's do.
func (st *Stats) ScoreTable() *ScoreTable {
	d := st.EndDay
	if d <= 0 || len(st.scoreIn) == 0 {
		return nil
	}
	t := &ScoreTable{Day: d, Exact: true, Parts: ScoreParts()}
	worth := map[int]int64{}
	for k, tr := range st.Traders {
		if d > len(st.scoreIn[k]) {
			continue
		}
		in := st.scoreIn[k][d-1]
		s := ScoreOf(in)
		row := ScoreRow{Name: tr.Name, Rival: tr.Rival, Score: s.Total}
		for _, p := range scoreWeights {
			row.Parts = append(row.Parts, s.Parts[p.Key])
		}
		worth[len(t.Rows)] = in.Worth
		t.Rows = append(t.Rows, row)
	}
	idx := make([]int, len(t.Rows))
	for i := range idx {
		idx[i] = i
	}
	slices.SortStableFunc(idx, func(a, b int) int {
		if c := cmp.Compare(t.Rows[b].Score, t.Rows[a].Score); c != 0 {
			return c
		}
		return cmp.Compare(worth[b], worth[a])
	})
	rows := make([]ScoreRow, len(idx))
	for i, j := range idx {
		rows[i] = t.Rows[j]
		rows[i].Rank = i + 1
	}
	t.Rows = rows
	return t
}

// MyScore is a member's line for the Time win on the To win tab: their
// published score and place, nil before any is published. Public data
// only, as the Score tab shows it.
func MyScore(ctx context.Context, db users.DB, universeID, userID string) (*ScoreRow, int, error) {
	t, err := PublicScores(ctx, db, universeID)
	if err != nil || t == nil {
		return nil, 0, err
	}
	name, err := MemberTrader(ctx, db, universeID, userID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, 0, err
	}
	for _, r := range t.Rows {
		if name != "" && strings.EqualFold(r.Name, name) {
			return &r, t.Day, nil
		}
	}
	return nil, t.Day, nil
}

// ExactScores is the exact score table of a game that is over (rules r,
// result res), as its page's Score tab shows it; nil without history.
func ExactScores(ctx context.Context, db users.DB, universeID string, r *Rules, res *Result) (*ScoreTable, error) {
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
	return st.ScoreTable(), nil
}
