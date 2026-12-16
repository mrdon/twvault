// Package audit records what admins (and the system, acting for them)
// did to accounts. Rows are append-only: nothing updates or deletes them.
package audit

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mrdon/twvault/twmp/internal/users"
)

// Actions recorded in the log.
const (
	RoleGrant      = "role.grant"
	RoleRevoke     = "role.revoke"
	UserDisable    = "user.disable"
	UserEnable     = "user.enable"
	SessionsRevoke = "sessions.revoke"
	SettingSet     = "setting.set"
	GameDelete     = "game.delete"
	// GameForward: a player fast forwarded their game a day
	// (turns.Service.FastForward); not an admin action, kept for the
	// record.
	GameForward = "game.forward"
	// GameLoad: a game's owner loaded one of its saves (internal/saves).
	GameLoad = "game.load"
	// GameChoice: a won (or settled) game's owner chose to keep playing
	// or end the game (internal/victory, Choose).
	GameChoice = "game.choice"
)

// Entry is one audit row, with handles resolved for display.
type Entry struct {
	ID         int64
	ActorID    *string
	ActorName  string
	Action     string
	TargetID   *string
	TargetName string
	Detail     map[string]any
	CreatedAt  time.Time
}

// Record appends an entry. actor is nil for the system (bootstrap, CLI).
// Pass the same tx as the change so the change and its record commit
// together.
func Record(ctx context.Context, db users.DB, actor *string, action string, target *string, detail map[string]any) error {
	if detail == nil {
		detail = map[string]any{}
	}
	b, err := json.Marshal(detail)
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, `INSERT INTO audit_log (actor_id, action, target_user_id, detail)
		VALUES ($1, $2, $3, $4)`, actor, action, target, b)
	if err != nil {
		return fmt.Errorf("audit: %w", err)
	}
	return nil
}

// List returns recent entries, newest first, optionally for one target.
func List(ctx context.Context, db users.DB, target string, limit int) ([]Entry, error) {
	rows, err := db.Query(ctx, `SELECT a.id, a.actor_id, coalesce(au.handle, au.display_name, ''),
			a.action, a.target_user_id, coalesce(tu.handle, tu.display_name, ''), a.detail, a.created_at
		FROM audit_log a
		LEFT JOIN users au ON au.id = a.actor_id
		LEFT JOIN users tu ON tu.id = a.target_user_id
		WHERE $1 = '' OR a.target_user_id::text = $1
		ORDER BY a.id DESC LIMIT $2`, target, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Entry, error) {
		var e Entry
		err := r.Scan(&e.ID, &e.ActorID, &e.ActorName, &e.Action, &e.TargetID, &e.TargetName, &e.Detail, &e.CreatedAt)
		return e, err
	})
}
