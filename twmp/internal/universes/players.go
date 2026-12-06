package universes

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mrdon/twvault/twmp/internal/users"
)

// Player is one member of a universe.
type Player struct {
	Handle       string
	Role         string // "owner" or "player"
	LastPlayedAt *time.Time
	// DoneDay is the game day they last finished (universes.DayAllDone).
	DoneDay *time.Time
}

// DoneOn reports whether the player is done for the game's day day.
func (p Player) DoneOn(day time.Time) bool { return p.DoneDay != nil && sameDay(*p.DoneDay, day) }

// Players lists a universe's members, the owner first, then by who
// played most recently.
func Players(ctx context.Context, db users.DB, id string) ([]Player, error) {
	rows, err := db.Query(ctx, `SELECT h.handle, m.role, m.last_played_at, m.done_day
		FROM universe_members m JOIN users h ON h.id = m.user_id
		WHERE m.universe_id = $1
		ORDER BY m.role = 'owner' DESC, m.last_played_at DESC NULLS LAST, h.handle`, id)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Player, error) {
		var p Player
		err := r.Scan(&p.Handle, &p.Role, &p.LastPlayedAt, &p.DoneDay)
		return p, err
	})
}

// InviteToken returns the universe's current invite token, "" if there is
// none (never made, revoked, or made before tokens were kept).
func InviteToken(ctx context.Context, db users.DB, id string) (string, error) {
	var tok *string
	if err := db.QueryRow(ctx, `SELECT invite_token FROM universes WHERE id = $1`, id).Scan(&tok); err != nil {
		return "", err
	}
	if tok == nil {
		return "", nil
	}
	return *tok, nil
}

// RevokeInvite turns the universe's invite link off.
func RevokeInvite(ctx context.Context, db users.DB, id string) error {
	_, err := db.Exec(ctx, `UPDATE universes SET invite_hash = NULL, invite_token = NULL WHERE id = $1`, id)
	return err
}
