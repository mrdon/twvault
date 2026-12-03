package news

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mrdon/twvault/internal/events"
)

// Item is a Daily Journal entry as stored.
type Item struct {
	Day, Kind, Who, Text string
	SeenAt               time.Time
}

// SaveNews stores the journal entries a visit read, in the order shown,
// and returns how many were new. The journal only grows during a day and
// every visit shows the whole day's, so an entry's place in its day
// identifies it: one seen before is skipped.
func SaveNews(ctx context.Context, db *pgxpool.Pool, universeID string, ns []events.News) (int, error) {
	tx, err := db.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	idx := map[string]int{}
	added := 0
	now := time.Now()
	for i, n := range ns {
		at := idx[n.Date]
		idx[n.Date]++
		// Entries read in one visit keep their order within the second.
		tag, err := tx.Exec(ctx, `INSERT INTO game_news (universe_id, day, idx, kind, who, text, seen_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7) ON CONFLICT (universe_id, day, idx) DO NOTHING`,
			universeID, n.Date, at, n.Kind, n.Who, n.Text, now.Add(time.Duration(i)*time.Microsecond))
		if err != nil {
			return 0, err
		}
		added += int(tag.RowsAffected())
	}
	return added, tx.Commit(ctx)
}

// News lists a game's journal entries, newest first.
func News(ctx context.Context, db *pgxpool.Pool, universeID string, limit int) ([]Item, error) {
	rows, err := db.Query(ctx, `SELECT day, kind, who, text, seen_at FROM game_news
		WHERE universe_id = $1 ORDER BY seen_at DESC, idx DESC LIMIT $2`, universeID, limit)
	if err != nil {
		return nil, err
	}
	items, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Item, error) {
		var it Item
		err := r.Scan(&it.Day, &it.Kind, &it.Who, &it.Text, &it.SeenAt)
		return it, err
	})
	return mend(items), err
}

// SaveStandings stores the rankings listed after userID's turn.
func SaveStandings(ctx context.Context, db *pgxpool.Pool, universeID, userID string, ts []events.Ranked) error {
	b, err := json.Marshal(ts)
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, `INSERT INTO game_standings (universe_id, user_id, traders) VALUES ($1, $2, $3)`,
		universeID, userID, b)
	return err
}

// Standing is a trader's place now and how it moved.
type Standing struct {
	events.Ranked
	Was int // the place at the viewer's last turn; 0 if not ranked then (or no baseline)
}

// Up, Down: the trader moved since the viewer's last turn.
func (s Standing) Up() bool   { return s.Was > 0 && s.Rank < s.Was }
func (s Standing) Down() bool { return s.Was > 0 && s.Rank > s.Was }

// Standings is the latest rankings, compared with those listed after
// the viewer's own last turn.
type Standings struct {
	Traders []Standing
	TakenAt time.Time
	Since   bool     // there is a baseline: the viewer has played
	Moves   []string // "Kestrel climbed to #2", in rank order
}

// Latest loads a game's latest standings for viewerID; nil if none yet.
func Latest(ctx context.Context, db *pgxpool.Pool, universeID, viewerID string) (*Standings, error) {
	cur, at, err := standings(ctx, db, `SELECT traders, taken_at FROM game_standings
		WHERE universe_id = $1 ORDER BY taken_at DESC LIMIT 1`, universeID)
	if cur == nil || err != nil {
		return nil, err
	}
	// The baseline is the rankings as they were before the viewer's last
	// turn, so what happened to them in it (a fall, say) shows too. With
	// nothing listed before it, the rankings just after it.
	base, _, err := standings(ctx, db, `SELECT traders, taken_at FROM game_standings
		WHERE universe_id = $1 AND taken_at < (SELECT max(taken_at) FROM game_standings
			WHERE universe_id = $1 AND user_id::text = $2)
		ORDER BY taken_at DESC LIMIT 1`, universeID, viewerID)
	if err == nil && base == nil {
		base, _, err = standings(ctx, db, `SELECT traders, taken_at FROM game_standings
			WHERE universe_id = $1 AND user_id::text = $2 ORDER BY taken_at DESC LIMIT 1`, universeID, viewerID)
	}
	if err != nil {
		return nil, err
	}
	return compare(cur, base, at), nil
}

func standings(ctx context.Context, db *pgxpool.Pool, q string, args ...any) ([]events.Ranked, time.Time, error) {
	var raw []byte
	var at time.Time
	err := db.QueryRow(ctx, q, args...).Scan(&raw, &at)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, at, nil
	}
	if err != nil {
		return nil, at, err
	}
	var ts []events.Ranked
	if err := json.Unmarshal(raw, &ts); err != nil {
		return nil, at, err
	}
	return ts, at, nil
}

// compare marks how each trader in cur moved from base (nil: no base).
func compare(cur, base []events.Ranked, at time.Time) *Standings {
	was := map[string]int{}
	for _, t := range base {
		was[t.Name] = t.Rank
	}
	s := &Standings{TakenAt: at, Since: base != nil}
	for _, t := range cur {
		st := Standing{Ranked: t, Was: was[t.Name]}
		s.Traders = append(s.Traders, st)
		switch {
		case !s.Since:
		case st.Up():
			s.Moves = append(s.Moves, fmt.Sprintf("%s climbed to #%d", t.Name, t.Rank))
		case st.Down():
			s.Moves = append(s.Moves, fmt.Sprintf("%s fell to #%d", t.Name, t.Rank))
		case st.Was == 0:
			s.Moves = append(s.Moves, fmt.Sprintf("%s joined at #%d", t.Name, t.Rank))
		}
	}
	return s
}
