package replays

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mrdon/twvault/internal/screen"
)

// Publishing shows one of a player's highlights to their game: every
// member sees it in the feed, and anyone sees it on a public game. Only
// the highlight's own moment is shown (Window), never the rest of the
// turn, so publishing one moment leaks nothing else the player saw.

// SetPublished publishes or unpublishes a highlight. Only its own player
// may: userID must match.
func SetPublished(ctx context.Context, db *pgxpool.Pool, id, userID string, on bool) error {
	tag, err := db.Exec(ctx, `UPDATE highlights SET
		published_at = CASE WHEN $3 THEN coalesce(published_at, now()) ELSE NULL END
		WHERE id::text = $1 AND user_id = $2`, id, userID, on)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// Published lists a game's published highlights, newest first.
func Published(ctx context.Context, db *pgxpool.Pool, universeID string, limit int) ([]*Highlight, error) {
	rows, err := db.Query(ctx, `SELECT `+hlCols+`, h.published_at`+hlFrom+`WHERE h.universe_id = $1
		AND h.published_at IS NOT NULL ORDER BY h.published_at DESC LIMIT $2`, universeID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Highlight
	for rows.Next() {
		var h Highlight
		if err := rows.Scan(&h.ID, &h.RecordingID, &h.UniverseID, &h.UserID, &h.Kind, &h.Text, &h.Seq,
			&h.StartMS, &h.AtMS, &h.EndMS, &h.CreatedAt, &h.GIFKey, &h.Shared, &h.Published, &h.Player, &h.Game,
			&h.PublishedAt); err != nil {
			return nil, err
		}
		out = append(out, &h)
	}
	return out, rows.Err()
}

// PublishedCounts is how many highlights each of the games has published.
func PublishedCounts(ctx context.Context, db *pgxpool.Pool, universeIDs []string) (map[string]int, error) {
	rows, err := db.Query(ctx, `SELECT universe_id::text, count(*) FROM highlights
		WHERE universe_id::text = ANY($1) AND published_at IS NOT NULL GROUP BY universe_id`, universeIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var id string
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			return nil, err
		}
		out[id] = n
	}
	return out, rows.Err()
}

// Window is a highlight's own part of its turn's screen output, for the
// viewer: the screen as it was at the start, drawn afresh, then the
// output to the end, with times from the start. The output before it
// only builds that first screen and is not sent, as with the clip.
func (s *Service) Window(ctx context.Context, h *Highlight) ([]Chunk, int64, error) {
	rec, err := GetRecording(ctx, s.Pool, h.RecordingID)
	if err != nil {
		return nil, 0, err
	}
	all, err := s.Screen(ctx, rec)
	if err != nil {
		return nil, 0, err
	}
	scr := screen.New(screen.Width, screen.Height)
	var out []Chunk
	for _, c := range all {
		if c.At > h.EndMS {
			break
		}
		if c.At < h.StartMS {
			scr.Write(c.Data)
			continue
		}
		if out == nil {
			out = append(out, Chunk{At: 0, Data: scr.Dump()})
		}
		out = append(out, Chunk{At: c.At - h.StartMS, Data: c.Data})
	}
	if out == nil {
		out = []Chunk{{At: 0, Data: scr.Dump()}}
	}
	return out, h.EndMS - h.StartMS, nil
}
