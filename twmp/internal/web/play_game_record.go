package web

import (
	"context"
	"time"

	"github.com/mrdon/twvault/twmp/internal/assist"
	"github.com/mrdon/twvault/twmp/internal/news"
	"github.com/mrdon/twvault/twmp/internal/universes"
	"github.com/mrdon/twvault/twmp/internal/victory"
)

// Record items the helper's model may read (assist.GameFacts): about
// what What happened lists.
const (
	recordBulletins = 20
	recordNews      = 30
)

// gameRecord is the game's public record for userID's helper: what the
// game page and What happened show every member (the win rules, the
// day and result, the rankings, the Daily Journal, the Daily Log and
// the Score tab), never the referee's census or anyone's progress. Read afresh each
// time, so a long call sees the day move on.
func (s *Server) gameRecord(universeID, userID string) assist.GameRecord {
	if s.auth == nil || s.auth.Pool == nil {
		return nil
	}
	db := s.auth.Pool
	return func(ctx context.Context) (assist.GameFacts, error) {
		var g assist.GameFacts
		u, err := universes.Get(ctx, db, universeID, userID)
		if err != nil {
			return g, err
		}
		g.Rules, g.Day, g.Over = u.Victory, u.GameDayNumber(time.Now()), u.Over()
		res, err := victory.GameResult(ctx, db, universeID)
		if err != nil {
			return g, err
		} else if res != nil {
			g.Result = &assist.GameResult{Winner: res.Winner, Win: res.Win, How: res.How}
		}
		// The Score tab as the game page shows it, and nothing more.
		if u.Victory != nil && statsVisible(u, res) {
			if g.Scores, err = victory.ExactScores(ctx, db, universeID, u.Victory, res); err != nil {
				return g, err
			}
		} else if u.Victory != nil {
			if g.Scores, err = victory.PublicScores(ctx, db, universeID); err != nil {
				return g, err
			}
		}
		if err := db.QueryRow(ctx, `SELECT coalesce(trader_name, '') FROM universe_members
			WHERE universe_id = $1 AND user_id = $2`, universeID, userID).Scan(&g.You); err != nil {
			return g, err
		}
		st, err := news.Latest(ctx, db, universeID, userID)
		if err != nil {
			return g, err
		}
		if st != nil {
			g.RankedAt = st.TakenAt
			for _, t := range st.Traders {
				g.Rankings = append(g.Rankings, t.Ranked)
			}
		}
		rows, err := db.Query(ctx, `SELECT b.kind, b.win, coalesce(m.trader_name, ''), b.text, b.created_at
			FROM game_bulletins b LEFT JOIN universe_members m ON m.universe_id = b.universe_id AND m.user_id = b.user_id
			WHERE b.universe_id = $1 ORDER BY b.created_at DESC, b.id DESC LIMIT $2`, universeID, recordBulletins)
		if err != nil {
			return g, err
		}
		for rows.Next() {
			var b assist.GameBulletin
			if err := rows.Scan(&b.Kind, &b.Win, &b.Who, &b.Text, &b.At); err != nil {
				rows.Close()
				return g, err
			}
			g.Bulletins = append(g.Bulletins, b)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return g, err
		}
		items, err := news.News(ctx, db, universeID, recordNews)
		if err != nil {
			return g, err
		}
		for _, it := range items {
			g.News = append(g.News, assist.GameNews{Kind: it.Kind, Who: it.Who, Day: it.Day})
		}
		return g, nil
	}
}
