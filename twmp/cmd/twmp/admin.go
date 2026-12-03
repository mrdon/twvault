package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/mrdon/twvault/twmp/internal/admin"
	"github.com/mrdon/twvault/twmp/internal/db"
	"github.com/mrdon/twvault/twmp/internal/users"
)

const adminUsage = `usage: twmp admin grant <email> [role]
       twmp admin revoke <email> [role]

role defaults to admin. The user must have signed in once already.
On Dokku: dokku run twkelvin twmp admin grant you@example.com`

// adminCommand grants or revokes a role from the shell, for bootstrapping
// the first admin or recovering when no admin can sign in. It needs only
// DATABASE_URL; the audit log records the actor as the system.
func adminCommand(args []string) error {
	if len(args) < 2 || len(args) > 3 || (args[0] != "grant" && args[0] != "revoke") {
		return errors.New(adminUsage)
	}
	role := users.RoleAdmin
	if len(args) == 3 {
		role = args[2]
	}
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		return errors.New("DATABASE_URL is not set")
	}
	ctx := context.Background()
	pool, err := db.Connect(ctx, url)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := db.Migrate(ctx, pool); err != nil {
		return err
	}
	u, err := users.ByEmail(ctx, pool, args[1])
	if errors.Is(err, users.ErrNotFound) {
		return fmt.Errorf("no user with email %s: sign in once first, then run this again", args[1])
	}
	if err != nil {
		return err
	}
	a := &admin.Admin{Pool: pool}
	if args[0] == "grant" {
		err = a.GrantRole(ctx, nil, u.ID, role)
	} else {
		err = a.RevokeRole(ctx, nil, u.ID, role)
	}
	if err != nil {
		return err
	}
	fmt.Printf("%s: %s %s\n", u.Name(), args[0], role)
	return nil
}
