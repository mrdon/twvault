package users

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Global roles. "user" is implicit: every enabled account has it and it
// isn't stored. Grantable roles are rows in the roles table, so adding
// one (e.g. moderator) is a migration, not a code change to an enum.
const (
	RoleUser      = "user"
	RoleAdmin     = "admin"
	RoleModerator = "moderator"
)

// ErrUnknownRole means the role isn't in the roles table.
var ErrUnknownRole = errors.New("unknown role")

// Role is a grantable role.
type Role struct {
	Name        string
	Description string
}

// AllRoles lists the grantable roles.
func AllRoles(ctx context.Context, db DB) ([]Role, error) {
	rows, err := db.Query(ctx, `SELECT name, description FROM roles ORDER BY name`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Role])
}

// Roles lists a user's granted roles (not including the implicit "user").
func Roles(ctx context.Context, db DB, userID string) ([]string, error) {
	rows, err := db.Query(ctx, `SELECT role FROM user_roles WHERE user_id = $1 ORDER BY role`, userID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// GrantRole gives a user a role. It reports whether anything changed,
// so callers only audit real grants.
func GrantRole(ctx context.Context, db DB, userID, role string, by *string) (bool, error) {
	tag, err := db.Exec(ctx, `INSERT INTO user_roles (user_id, role, granted_by)
		VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`, userID, role, by)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23503" {
		if pgErr.ConstraintName == "user_roles_role_fkey" {
			return false, ErrUnknownRole
		}
		return false, ErrNotFound
	}
	if err != nil {
		return false, fmt.Errorf("granting role: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}

// RevokeRole takes a role away, reporting whether the user had it.
func RevokeRole(ctx context.Context, db DB, userID, role string) (bool, error) {
	tag, err := db.Exec(ctx, `DELETE FROM user_roles WHERE user_id = $1 AND role = $2`, userID, role)
	if err != nil {
		return false, fmt.Errorf("revoking role: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}

// CountWithRole counts enabled users holding a role (used to stop the
// last admin from removing themselves).
func CountWithRole(ctx context.Context, db DB, role string) (int, error) {
	var n int
	err := db.QueryRow(ctx, `SELECT count(*) FROM user_roles r JOIN users u ON u.id = r.user_id
		WHERE r.role = $1 AND u.disabled_at IS NULL`, role).Scan(&n)
	return n, err
}
