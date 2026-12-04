package universes

import (
	"context"
	"errors"

	"github.com/mrdon/twvault/twmp/internal/helpers"
	"github.com/mrdon/twvault/twmp/internal/users"
)

// ErrNoSuchHelper: the helper isn't one on offer.
var ErrNoSuchHelper = errors.New("no such helper")

// SetAllowHelpers changes whether players may play through a helper.
// Players' choices are kept when helpers are turned off, so turning
// them back on restores them.
func SetAllowHelpers(ctx context.Context, db users.DB, id string, allow bool) error {
	tag, err := db.Exec(ctx, `UPDATE universes SET allow_helpers = $2 WHERE id = $1`, id, allow)
	if err == nil && tag.RowsAffected() != 1 {
		err = ErrNotFound
	}
	return err
}

// SetHelper records the member's choice of helper for the universe
// (a helpers key, "" for none). ErrNotFound if they aren't a member.
func SetHelper(ctx context.Context, db users.DB, universeID, userID, key string) error {
	if _, ok := helpers.Lookup(key); key != "" && !ok {
		return ErrNoSuchHelper
	}
	if key == "" {
		key = helpers.None // "" means not chosen yet, which plays through one
	}
	tag, err := db.Exec(ctx, `UPDATE universe_members SET helper = $3 WHERE universe_id = $1 AND user_id = $2`,
		universeID, userID, key)
	if err == nil && tag.RowsAffected() != 1 {
		err = ErrNotFound
	}
	return err
}
