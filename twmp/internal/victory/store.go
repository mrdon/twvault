package victory

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// Storage for the referee: one game's members and their progress, read
// and written inside the caller's transaction.

// member is a trader the referee judges: a member of the game, by the
// name their trader is called in under (the caller name, the BBS name
// in the game's player record), or one of its computer rivals, which
// race for the same wins (rival set, id empty, slot its own).
type member struct {
	id, handle string
	rival      bool
	slot       int
}

// members are the game's traders to judge: first actor (whose turn took
// the census), then the rest of the members in the order they joined,
// then the rivals by slot, so who is judged first, and wins a census two
// could win, never depends on map order.
func members(ctx context.Context, tx pgx.Tx, universeID, actor string) ([]member, error) {
	rows, err := tx.Query(ctx, `SELECT id, handle, rival, slot FROM (
			SELECT m.user_id::text AS id, m.trader_name AS handle, false AS rival, 0 AS slot,
				m.user_id::text = $2 AS actor, m.joined_at AS at, m.user_id AS uid
			FROM universe_members m WHERE m.universe_id = $1
			UNION ALL
			SELECT '', r.name, true, r.slot, false, NULL, NULL
			FROM universe_rivals r WHERE r.universe_id = $1) t
		ORDER BY actor DESC, rival, at, uid, slot`, universeID, actor)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (member, error) {
		var m member
		err := r.Scan(&m.id, &m.handle, &m.rival, &m.slot)
		return m, err
	})
}

func loadStates(ctx context.Context, tx pgx.Tx, universeID string, m member) (map[Win]State, error) {
	q, who := `SELECT win, state FROM victory_progress WHERE universe_id = $1 AND user_id = $2`, any(m.id)
	if m.rival {
		q, who = `SELECT win, state FROM rival_victory_progress WHERE universe_id = $1 AND slot = $2`, m.slot
	}
	rows, err := tx.Query(ctx, q, universeID, who)
	if err != nil {
		return nil, err
	}
	out := map[Win]State{}
	var win string
	var st State
	_, err = pgx.ForEachRow(rows, []any{&win, &st}, func() error {
		out[Win(win)] = st
		st = State{}
		return nil
	})
	return out, err
}

func saveProgress(ctx context.Context, tx pgx.Tx, universeID string, m member, p Progress, st State,
	wealth int64) error {
	q, who := `INSERT INTO victory_progress (universe_id, user_id, win, share, state, wealth, value)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (universe_id, user_id, win) DO UPDATE
			SET share = EXCLUDED.share, state = EXCLUDED.state, wealth = EXCLUDED.wealth, value = EXCLUDED.value,
				updated_at = now()`, any(m.id)
	if m.rival {
		q, who = `INSERT INTO rival_victory_progress (universe_id, slot, win, share, state, wealth, value)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (universe_id, slot, win) DO UPDATE
			SET share = EXCLUDED.share, state = EXCLUDED.state, wealth = EXCLUDED.wealth, value = EXCLUDED.value,
				updated_at = now()`, m.slot
	}
	_, err := tx.Exec(ctx, q, universeID, who, string(p.Win), p.Share, st, wealth, p.Value)
	return err
}

// handle is the name everyone in the game knows a player by: the
// caller name their trader plays under.
func handle(ctx context.Context, tx pgx.Tx, universeID, userID string) (string, error) {
	var h string
	err := tx.QueryRow(ctx, `SELECT trader_name FROM universe_members
		WHERE universe_id = $1 AND user_id = $2`, universeID, userID).Scan(&h)
	return h, err
}

func bulletin(ctx context.Context, tx pgx.Tx, universeID, userID string, win Win, kind, text string) error {
	var uid any
	if userID != "" {
		uid = userID
	}
	_, err := tx.Exec(ctx, `INSERT INTO game_bulletins (universe_id, user_id, win, kind, text) VALUES ($1, $2, $3, $4, $5)`,
		universeID, uid, string(win), kind, text)
	return err
}

// end records how the game ended and closes it to new turns. The
// winner is a member (winnerID) or a rival (rival, its name), or
// neither.
func end(ctx context.Context, tx pgx.Tx, universeID, winnerID, rival string, win Win, how string, share float64,
	text string) error {
	var uid, rid any
	if winnerID != "" {
		uid = winnerID
	}
	if rival != "" {
		rid = rival
	}
	if _, err := tx.Exec(ctx, `UPDATE universes SET ended_at = now() WHERE id = $1`, universeID); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO game_results (universe_id, winner_id, win, how, share, text, winner_rival)
		VALUES ($1, $2, $3, $4, $5, $6, $7) ON CONFLICT (universe_id) DO NOTHING`,
		universeID, uid, string(win), how, share, text, rid)
	return err
}
