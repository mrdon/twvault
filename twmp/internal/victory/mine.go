package victory

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/users"
)

// Mine is a member's own standing toward each win that is on, for the
// game page's "To win" tab while the game is on.
//
// Fog of war: the referee's census reads every trader, but only the
// member's own progress rows are read here, and the only other traders
// it tells of are what the game itself makes public: the game's trader
// rankings (game_standings, read from the in-game listing every player
// can see) and the bulletins everyone in the game was told
// (game_bulletins). Nobody else's progress, numbers or place is read,
// and no rank is worked out from the census.
type Mine struct {
	// Measured is the census that last measured them; nil before their
	// first.
	Measured *time.Time
	Wins     []MyWin
}

// MyWin is one win's line.
type MyWin struct {
	Label  string // "Planet bases"
	Target string // "3 planets with level 4 citadels, held 2 days"
	// Now is where they are: "2 of 3 planets with level 4 citadels";
	// "" before their first census.
	Now     string
	Held    string // "held 1 of 2 days"; "" for a win without a hold
	Percent int    // toward the target, 0-100, for the bar
	// Rank is their place in the game's own rankings, for a win the
	// game ranks: "#2 of 5 traders in the game's rankings".
	Rank   string
	RankAt time.Time
	// News is the latest bulletin about this win everyone was told,
	// about anyone.
	News   string
	NewsAt time.Time
	// Score: the Time win's line, which has no bar: Now is their
	// published score and place, Held the days left.
	Score bool
}

// ranked are the wins the game's own trader rankings order: 1.03d
// ranks traders by experience.
var ranked = map[Win]bool{Experience: true}

// MineOf is userID's standing in universe universeID with rules r on
// its day number day; nil for a game without wins.
func MineOf(ctx context.Context, db users.DB, universeID, userID string, r *Rules, day int) (*Mine, error) {
	if r == nil {
		return nil, nil
	}
	type row struct {
		share float64
		value *int64
		state State
		at    time.Time
	}
	rows, err := db.Query(ctx, `SELECT win, share, value, state, updated_at FROM victory_progress
		WHERE universe_id = $1 AND user_id = $2`, universeID, userID)
	if err != nil {
		return nil, err
	}
	mine := map[Win]row{}
	var win string
	var x row
	if _, err := pgx.ForEachRow(rows, []any{&win, &x.share, &x.value, &x.state, &x.at}, func() error {
		mine[Win(win)] = x
		x = row{}
		return nil
	}); err != nil {
		return nil, err
	}
	place, total, rankAt, err := myRank(ctx, db, universeID, userID)
	if err != nil {
		return nil, err
	}
	news, err := latestNews(ctx, db, universeID)
	if err != nil {
		return nil, err
	}
	m := &Mine{}
	if r.Timed() {
		w, err := myTime(ctx, db, universeID, userID, *r, day)
		if err != nil {
			return nil, err
		}
		m.Wins = append(m.Wins, w)
	}
	for _, t := range r.Targets {
		c, ok := Lookup(t.Win)
		if !ok {
			continue
		}
		w := MyWin{Label: c.Label(), Target: Describe(t)}
		if p, ok := mine[t.Win]; ok {
			if m.Measured == nil || p.at.After(*m.Measured) {
				at := p.at
				m.Measured = &at
			}
			w.Percent = int(math.Floor(min(max(p.share, 0), 1) * 100))
			if p.value != nil {
				w.Now = c.Reached(t, Progress{Win: t.Win, Value: *p.value, Share: p.share})
			} else {
				// Measured before values were kept: the next census
				// fills it in.
				w.Now = itoa(w.Percent) + "% of the way"
			}
			if t.Hold > 0 {
				held := 0
				if p.state.Since != nil {
					last := p.at // the game's day it was last checked on, when kept
					if p.state.BaseDay != nil {
						last = *p.state.BaseDay
					}
					held = min(Nights(*p.state.Since, last), t.Hold)
				}
				w.Held = "held " + itoa(held) + " of " + days(t.Hold)
			}
		}
		if ranked[t.Win] && place > 0 {
			w.Rank, w.RankAt = "#"+itoa(place)+" of "+itoa(total)+" traders in the game's rankings", rankAt
		}
		if n, ok := news[t.Win]; ok {
			w.News, w.NewsAt = n.Text, n.At
		}
		m.Wins = append(m.Wins, w)
	}
	return m, nil
}

// myRank is userID's trader's place in the game's latest trader
// rankings, as the game listed them to a player, and how many were
// listed; 0 when they aren't listed or none were read yet.
func myRank(ctx context.Context, db users.DB, universeID, userID string) (int, int, time.Time, error) {
	var raw []byte
	var at time.Time
	var name string
	err := db.QueryRow(ctx, `SELECT s.traders, s.taken_at, m.trader_name
		FROM game_standings s JOIN universe_members m ON m.universe_id = s.universe_id AND m.user_id = $2
		WHERE s.universe_id = $1 ORDER BY s.taken_at DESC LIMIT 1`, universeID, userID).Scan(&raw, &at, &name)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, 0, at, nil
	}
	if err != nil {
		return 0, 0, at, err
	}
	var ts []events.Ranked
	if err := json.Unmarshal(raw, &ts); err != nil {
		return 0, 0, at, err
	}
	for _, t := range ts {
		if name != "" && t.Name == name {
			return t.Rank, len(ts), at, nil
		}
	}
	return 0, len(ts), at, nil
}

// latestNews is the newest warning, target met or surge told for each
// win: bulletins everyone in the game read.
func latestNews(ctx context.Context, db users.DB, universeID string) (map[Win]Told, error) {
	rows, err := db.Query(ctx, `SELECT DISTINCT ON (win) win, kind, text, created_at FROM game_bulletins
		WHERE universe_id = $1 AND win <> '' AND kind IN ('warn', 'complete', 'surge')
		ORDER BY win, created_at DESC, id DESC`, universeID)
	if err != nil {
		return nil, err
	}
	out := map[Win]Told{}
	var win string
	var t Told
	_, err = pgx.ForEachRow(rows, []any{&win, &t.Kind, &t.Text, &t.At}, func() error {
		out[Win(win)] = t
		return nil
	})
	return out, err
}

// myTime is the Time win's line: the member's published score and place
// (the Score tab's, public), and the days left, today counted.
func myTime(ctx context.Context, db users.DB, universeID, userID string, r Rules, day int) (MyWin, error) {
	w := MyWin{Label: TimeLabel, Target: "the highest score after " + days(r.Days), Score: true, Now: "no score yet"}
	row, _, err := MyScore(ctx, db, universeID, userID)
	if err != nil {
		return w, err
	}
	if row != nil {
		w.Now = "score " + Comma(row.Score) + " · #" + itoa(row.Rank)
	}
	switch left := r.Days - day + 1; {
	case left <= 1:
		w.Held = "the last day"
	default:
		w.Held = days(left) + " left"
	}
	return w, nil
}
