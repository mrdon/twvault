package referee

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/mrdon/twvault/twmp/internal/victory"
)

// Storage for the referee: one game's members and their progress, read
// and written inside the caller's transaction.

// member is a member of a game, by the name their trader is called in
// under (the caller name): the BBS name in the game's player record.
type member struct {
	id, handle string
}

// members are the game's members: first actor (whose turn took the
// census), then the rest in the order they joined, so who is judged
// first, and wins a census two could win, never depends on map order.
func members(ctx context.Context, tx pgx.Tx, universeID, actor string) ([]member, error) {
	rows, err := tx.Query(ctx, `SELECT m.user_id::text,
			coalesce(nullif(u.handle, ''), nullif(u.display_name, ''), 'Player')
		FROM universe_members m JOIN users u ON u.id = m.user_id
		WHERE m.universe_id = $1
		ORDER BY m.user_id::text = $2 DESC, m.joined_at, m.user_id`, universeID, actor)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (member, error) {
		var m member
		err := r.Scan(&m.id, &m.handle)
		return m, err
	})
}

func loadStates(ctx context.Context, tx pgx.Tx, universeID, userID string) (map[victory.Win]victory.State, error) {
	rows, err := tx.Query(ctx, `SELECT win, state FROM victory_progress WHERE universe_id = $1 AND user_id = $2`,
		universeID, userID)
	if err != nil {
		return nil, err
	}
	out := map[victory.Win]victory.State{}
	var win string
	var st victory.State
	_, err = pgx.ForEachRow(rows, []any{&win, &st}, func() error {
		out[victory.Win(win)] = st
		st = victory.State{}
		return nil
	})
	return out, err
}

func saveProgress(ctx context.Context, tx pgx.Tx, universeID, userID string, p victory.Progress, st victory.State,
	wealth int64) error {
	_, err := tx.Exec(ctx, `INSERT INTO victory_progress (universe_id, user_id, win, share, state, wealth)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (universe_id, user_id, win) DO UPDATE
			SET share = EXCLUDED.share, state = EXCLUDED.state, wealth = EXCLUDED.wealth, updated_at = now()`,
		universeID, userID, string(p.Win), p.Share, st, wealth)
	return err
}

// handle is the name everyone in the game knows a player by: the
// caller name their trader plays under.
func handle(ctx context.Context, tx pgx.Tx, userID string) (string, error) {
	var h string
	err := tx.QueryRow(ctx, `SELECT coalesce(nullif(handle, ''), nullif(display_name, ''), 'Player')
		FROM users WHERE id = $1`, userID).Scan(&h)
	return h, err
}

func bulletin(ctx context.Context, tx pgx.Tx, universeID, userID string, win victory.Win, kind, text string) error {
	var uid any
	if userID != "" {
		uid = userID
	}
	_, err := tx.Exec(ctx, `INSERT INTO game_bulletins (universe_id, user_id, win, kind, text) VALUES ($1, $2, $3, $4, $5)`,
		universeID, uid, string(win), kind, text)
	return err
}

// end records how the game ended and closes it to new turns.
func end(ctx context.Context, tx pgx.Tx, universeID, winnerID string, win victory.Win, how string, share float64, text string) error {
	var uid any
	if winnerID != "" {
		uid = winnerID
	}
	if _, err := tx.Exec(ctx, `UPDATE universes SET ended_at = now() WHERE id = $1`, universeID); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO game_results (universe_id, winner_id, win, how, share, text)
		VALUES ($1, $2, $3, $4, $5, $6) ON CONFLICT (universe_id) DO NOTHING`,
		universeID, uid, string(win), how, share, text)
	return err
}
