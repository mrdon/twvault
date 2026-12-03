// Package admin holds the actions only admins may take: on accounts,
// server settings and games. Each one
// writes its change and its audit_log row in the same transaction, so
// the log can't miss an action or record one that didn't happen.
// Callers must have checked the actor's role (RequireRole("admin") on the
// web, or shell access for the CLI); actor is nil for the CLI.
package admin

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mrdon/twvault/twmp/internal/audit"
	"github.com/mrdon/twvault/twmp/internal/auth"
	"github.com/mrdon/twvault/twmp/internal/sitecfg"
	"github.com/mrdon/twvault/twmp/internal/users"
)

// ErrLastAdmin stops the site being left with nobody who can run it.
var ErrLastAdmin = errors.New("that is the last admin; grant admin to someone else first")

// ErrNoGame means the game to delete is already gone.
var ErrNoGame = errors.New("no such game")

// Admin performs audited account changes.
type Admin struct {
	Pool *pgxpool.Pool
}

// GrantRole gives target a role.
func (a *Admin) GrantRole(ctx context.Context, actor *string, target, role string) error {
	return pgx.BeginFunc(ctx, a.Pool, func(tx pgx.Tx) error {
		changed, err := users.GrantRole(ctx, tx, target, role, actor)
		if err != nil || !changed {
			return err
		}
		return audit.Record(ctx, tx, actor, audit.RoleGrant, &target, map[string]any{"role": role})
	})
}

// RevokeRole takes a role from target, refusing to remove the last admin.
func (a *Admin) RevokeRole(ctx context.Context, actor *string, target, role string) error {
	return pgx.BeginFunc(ctx, a.Pool, func(tx pgx.Tx) error {
		if role == users.RoleAdmin {
			if err := lockAdmins(ctx, tx); err != nil {
				return err
			}
			if err := guardLastAdmin(ctx, tx, target); err != nil {
				return err
			}
		}
		changed, err := users.RevokeRole(ctx, tx, target, role)
		if err != nil || !changed {
			return err
		}
		return audit.Record(ctx, tx, actor, audit.RoleRevoke, &target, map[string]any{"role": role})
	})
}

// SetDisabled switches an account off (ending its sessions) or back on.
func (a *Admin) SetDisabled(ctx context.Context, actor *string, target string, disabled bool) error {
	return pgx.BeginFunc(ctx, a.Pool, func(tx pgx.Tx) error {
		if disabled {
			if err := lockAdmins(ctx, tx); err != nil {
				return err
			}
			if err := guardLastAdmin(ctx, tx, target); err != nil {
				return err
			}
		}
		if err := users.SetDisabled(ctx, tx, target, disabled); err != nil {
			return err
		}
		action := audit.UserEnable
		detail := map[string]any{}
		if disabled {
			action = audit.UserDisable
			n, err := auth.RevokeAllSessions(ctx, tx, target)
			if err != nil {
				return err
			}
			detail["sessions_revoked"] = n
		}
		return audit.Record(ctx, tx, actor, action, &target, detail)
	})
}

// RevokeSessions signs target out everywhere.
func (a *Admin) RevokeSessions(ctx context.Context, actor *string, target string) (int64, error) {
	var n int64
	err := pgx.BeginFunc(ctx, a.Pool, func(tx pgx.Tx) error {
		var err error
		if n, err = auth.RevokeAllSessions(ctx, tx, target); err != nil {
			return err
		}
		return audit.Record(ctx, tx, actor, audit.SessionsRevoke, &target, map[string]any{"count": n})
	})
	return n, err
}

// lockAdmins serializes changes that could remove the last admin, so two
// admins demoting each other at once can't both succeed.
func lockAdmins(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('twmp_admins'))`)
	return err
}

func guardLastAdmin(ctx context.Context, tx pgx.Tx, target string) error {
	roles, err := users.Roles(ctx, tx, target)
	if err != nil {
		return err
	}
	isAdmin := false
	for _, r := range roles {
		isAdmin = isAdmin || r == users.RoleAdmin
	}
	if !isAdmin {
		return nil
	}
	n, err := users.CountWithRole(ctx, tx, users.RoleAdmin)
	if err != nil {
		return err
	}
	if n <= 1 {
		return ErrLastAdmin
	}
	return nil
}

// Counts summarizes the site for the dashboard.
type Counts struct {
	Users, Active7d, Disabled, Admins, LiveSessions, Logins24h int
}

// Stats reads the dashboard counts.
func (a *Admin) Stats(ctx context.Context) (Counts, error) {
	var c Counts
	err := a.Pool.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM users),
		(SELECT count(*) FROM users WHERE last_seen_at > now() - interval '7 days'),
		(SELECT count(*) FROM users WHERE disabled_at IS NOT NULL),
		(SELECT count(*) FROM user_roles WHERE role = 'admin'),
		(SELECT count(*) FROM sessions WHERE revoked_at IS NULL AND expires_at > now()),
		(SELECT count(*) FROM sessions WHERE created_at > now() - interval '1 day')`).
		Scan(&c.Users, &c.Active7d, &c.Disabled, &c.Admins, &c.LiveSessions, &c.Logins24h)
	return c, err
}

// SetSetting changes a server-wide setting, or resets it to its
// environment value or default when v is nil.
func (a *Admin) SetSetting(ctx context.Context, actor *string, key string, v *int) error {
	return pgx.BeginFunc(ctx, a.Pool, func(tx pgx.Tx) error {
		if err := sitecfg.Set(ctx, tx, key, v, actor); err != nil {
			return err
		}
		detail := map[string]any{"setting": key, "value": "default"}
		if v != nil {
			detail["value"] = *v
		}
		return audit.Record(ctx, tx, actor, audit.SettingSet, nil, detail)
	})
}

// DeleteUniverse deletes a game and its members. The caller removes its
// files afterwards (universes.Service.RemoveFiles); the expiry sweep
// catches any it misses.
func (a *Admin) DeleteUniverse(ctx context.Context, actor *string, id string) error {
	return pgx.BeginFunc(ctx, a.Pool, func(tx pgx.Tx) error {
		var name string
		err := tx.QueryRow(ctx, `DELETE FROM universes WHERE id = $1 RETURNING name`, id).Scan(&name)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNoGame
		}
		if err != nil {
			return err
		}
		return audit.Record(ctx, tx, actor, audit.GameDelete, nil, map[string]any{"game": name, "id": id})
	})
}
