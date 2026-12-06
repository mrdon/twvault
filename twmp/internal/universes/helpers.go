package universes

import (
	"context"
	"errors"

	"github.com/mrdon/twvault/twmp/internal/helpers"
	"github.com/mrdon/twvault/twmp/internal/users"
)

// ErrNoSuchHelper: the helper isn't one on offer.
var ErrNoSuchHelper = errors.New("no such helper")

// Helpers is which helpers a game allows: the period helpers players may
// play through, and Kelvin Helper, the built-in one beside direct calls.
type Helpers struct{ Period, Assist bool }

// SetHelpers changes which helpers the game allows. Players' choices of
// period helper are kept when those are turned off, so turning them back
// on restores them.
func SetHelpers(ctx context.Context, db users.DB, id string, h Helpers) error {
	tag, err := db.Exec(ctx, `UPDATE universes SET allow_helpers = $2, allow_assist = $3 WHERE id = $1`, id, h.Period, h.Assist)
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
