package replays

import (
	"context"
	"fmt"
	"strconv"
)

// Retag tags a game's recordings again with today's tagger, so a game
// played before a tagger change gets its highlights as they would be
// now. Each moment found replaces the one stored for the same turn and
// kind; a tagged moment no longer found (an attack now folded into its
// kill) goes, unless its player published or shared it. Clips stay.
// The recordings are replayed one at a time; progress goes to say.
func (s *Service) Retag(ctx context.Context, universeID string, say func(string)) error {
	s.init()
	rows, err := s.Pool.Query(ctx, `SELECT id::text FROM turn_recordings
		WHERE universe_id = $1 AND tagged_at IS NOT NULL AND tag_error IS NULL ORDER BY ended_at`, universeID)
	if err != nil {
		return err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for i, id := range ids {
		n, err := s.retagOne(ctx, id)
		if err != nil {
			return fmt.Errorf("recording %s: %w", id, err)
		}
		say(fmt.Sprintf("%d/%d %s: %d highlights", i+1, len(ids), id, n))
	}
	return nil
}

func (s *Service) retagOne(ctx context.Context, id string) (int, error) {
	s.sem <- struct{}{}
	defer func() { <-s.sem }()
	rec, err := GetRecording(ctx, s.Pool, id)
	if err != nil {
		return 0, err
	}
	file, cleanup, err := s.fetch(ctx, rec.Key)
	if err != nil {
		return 0, err
	}
	defer cleanup()
	p, err := Play(ctx, file, s.WorkDir)
	if err != nil {
		return 0, err
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	var keep []string
	for _, m := range p.Moments {
		keep = append(keep, strconv.FormatInt(m.Seq, 10)+" "+m.Kind)
		if _, err := tx.Exec(ctx, `INSERT INTO highlights
			(recording_id, universe_id, user_id, kind, text, seq, start_ms, at_ms, end_ms, created_at, value)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
			ON CONFLICT (recording_id, seq, kind) DO UPDATE SET text = excluded.text,
				start_ms = excluded.start_ms, at_ms = excluded.at_ms, end_ms = excluded.end_ms,
				created_at = excluded.created_at, value = excluded.value`,
			rec.ID, rec.UniverseID, rec.UserID, m.Kind, m.Text, m.Seq,
			m.Start.Milliseconds(), m.At.Milliseconds(), m.End.Milliseconds(),
			rec.StartedAt.Add(m.At), m.Value); err != nil {
			return 0, err
		}
	}
	if _, err := tx.Exec(ctx, `DELETE FROM highlights WHERE recording_id = $1 AND kind <> $2
		AND published_at IS NULL AND share_hash IS NULL AND NOT (seq::text || ' ' || kind = ANY($3))`,
		rec.ID, KindClip, keep); err != nil {
		return 0, err
	}
	return len(p.Moments), tx.Commit(ctx)
}
