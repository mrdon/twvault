package users

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// HelperStars keeps the helper's actions a player starred, on the
// account (helper_prefs.stars), so they follow the player to every game
// and computer. The helper (assist.Stars) reads them as a call starts
// and saves each change.
type HelperStars struct {
	DB     DB
	UserID string
}

// Load returns the starred item IDs, or nil when the player never
// starred or unstarred anything (the helper's defaults then apply).
// An empty, non-nil list means they unstarred everything.
func (s HelperStars) Load(ctx context.Context) ([]string, error) {
	var ids *[]string
	err := s.DB.QueryRow(ctx, `SELECT stars FROM helper_prefs WHERE user_id = $1`, s.UserID).Scan(&ids)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && ids == nil {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("helper stars: %w", err)
	}
	if *ids == nil {
		return []string{}, nil
	}
	return *ids, nil
}

// Save stores the starred item IDs. A player who never picked a layout
// gets a row with layout "" (none chosen), which the play page treats
// as no choice.
func (s HelperStars) Save(ctx context.Context, ids []string) error {
	if ids == nil {
		ids = []string{}
	}
	_, err := s.DB.Exec(ctx, `
		INSERT INTO helper_prefs (user_id, layout, stars) VALUES ($1, '', $2)
		ON CONFLICT (user_id) DO UPDATE SET stars = EXCLUDED.stars, updated_at = now()`,
		s.UserID, ids)
	if err != nil {
		return fmt.Errorf("save helper stars: %w", err)
	}
	return nil
}
