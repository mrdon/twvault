// Package helperdata records each player's latest data for a helper in a
// game: a period helper's files, or the built-in helper's notebook. The
// data itself is a write-once blob; the table (universe_helper_data)
// holds the key of the latest one.
package helperdata

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/twmp/internal/blob"
)

// Key is the blob of the player's latest data for helper, "" if none.
func Key(ctx context.Context, db *pgxpool.Pool, universeID, userID, helper string) (string, error) {
	var key string
	err := db.QueryRow(ctx, `SELECT blob_key FROM universe_helper_data
		WHERE universe_id = $1 AND user_id = $2 AND helper = $3`, universeID, userID, helper).Scan(&key)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return key, err
}

// Keep records key, a blob just put, as the player's latest data for
// helper, and drops the blob it replaces. If it can't be recorded, the
// new blob is dropped instead.
func Keep(ctx context.Context, db *pgxpool.Pool, blobs blob.Store, universeID, userID, helper, key string) error {
	var old *string
	err := db.QueryRow(ctx, `WITH prev AS (
			SELECT blob_key FROM universe_helper_data WHERE universe_id = $1 AND user_id = $2 AND helper = $3)
		INSERT INTO universe_helper_data (universe_id, user_id, helper, blob_key) VALUES ($1, $2, $3, $4)
		ON CONFLICT (universe_id, user_id, helper) DO UPDATE SET blob_key = EXCLUDED.blob_key, saved_at = now()
		RETURNING (SELECT blob_key FROM prev)`, universeID, userID, helper, key).Scan(&old)
	if err != nil {
		blobs.Delete(ctx, key)
		return err
	}
	if old != nil && *old != key {
		if err := blobs.Delete(ctx, *old); err != nil {
			log.Error("twmp: drop old helper data", "key", *old, "err", err)
		}
	}
	return nil
}
