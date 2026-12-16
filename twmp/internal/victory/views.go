package victory

import (
	"context"

	"github.com/mrdon/twvault/twmp/internal/ending"
	"github.com/mrdon/twvault/twmp/internal/users"
)

// Who sees which ending, and whether they have: the game page plays a
// member's ending once by itself (game_ending_views, by the result's
// decided_at, so a result after a load plays again), and it can be
// played again any time after.

// EndingOf is the ending trader viewer sees of a result: the winner
// their victory, everyone else (all of them when a rival won) Signal
// lost, naming the winner.
func EndingOf(f ending.Facts, viewer string) *ending.Stream {
	if f.Winner != "" && !f.Rival && f.Winner == viewer {
		return ending.Victory(f)
	}
	return ending.Defeat(f, viewer)
}

// MemberTrader is the name userID plays universeID under, "" for none.
func MemberTrader(ctx context.Context, db users.DB, universeID, userID string) (string, error) {
	var name string
	err := db.QueryRow(ctx, `SELECT coalesce((SELECT trader_name FROM universe_members
		WHERE universe_id = $1 AND user_id = $2), '')`, universeID, userID).Scan(&name)
	return name, err
}

// Unseen says the game has an ending userID hasn't seen yet.
func Unseen(ctx context.Context, db users.DB, universeID, userID string) (bool, error) {
	var unseen bool
	err := db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM game_results g WHERE g.universe_id = $1
			AND g.ending IS NOT NULL AND NOT EXISTS (SELECT 1 FROM game_ending_views v
				WHERE v.universe_id = g.universe_id AND v.user_id = $2 AND v.decided_at = g.decided_at))`,
		universeID, userID).Scan(&unseen)
	return unseen, err
}

// Seen records that userID has seen the game's ending.
func Seen(ctx context.Context, db users.DB, universeID, userID string) error {
	_, err := db.Exec(ctx, `INSERT INTO game_ending_views (universe_id, user_id, decided_at)
		SELECT universe_id, $2, decided_at FROM game_results WHERE universe_id = $1
		ON CONFLICT (universe_id, user_id) DO UPDATE SET decided_at = EXCLUDED.decided_at, seen_at = now()`,
		universeID, userID)
	return err
}
