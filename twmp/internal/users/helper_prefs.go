package users

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"
)

// The helper's layouts and skins the play page offers (static/assist.js).
// The server checks a choice against these so a stray POST can't store
// a name no page knows.
var (
	HelperLayouts = []string{"classic", "hud", "bridge", "off"}
	HelperSkins   = []string{"win95", "bbs", "lcars"}
)

// ErrHelperPref means a layout or skin the play page doesn't offer.
var ErrHelperPref = errors.New("unknown layout or skin")

// HelperPrefs is how a player's built-in helper looks. It is kept on the
// account, not only in one browser, so it follows them to any computer.
type HelperPrefs struct {
	Layout string            // "" until the player picks one
	Skins  map[string]string // layout -> skin; each layout keeps its own
}

// GetHelperPrefs returns the player's choices, empty if they made none.
func GetHelperPrefs(ctx context.Context, db DB, userID string) (HelperPrefs, error) {
	p := HelperPrefs{Skins: map[string]string{}}
	err := db.QueryRow(ctx, `SELECT layout, skins FROM helper_prefs WHERE user_id = $1`, userID).
		Scan(&p.Layout, &p.Skins)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, nil
	}
	if err != nil {
		return p, fmt.Errorf("helper prefs: %w", err)
	}
	return p, nil
}

// SetHelperPrefs saves the layout in use and, unless skin is "" (off
// wears none), the skin it wears. Other layouts keep their skins.
func SetHelperPrefs(ctx context.Context, db DB, userID, layout, skin string) error {
	if !slices.Contains(HelperLayouts, layout) || (skin != "" && !slices.Contains(HelperSkins, skin)) {
		return ErrHelperPref
	}
	_, err := db.Exec(ctx, `
		INSERT INTO helper_prefs (user_id, layout, skins)
		VALUES ($1, $2, CASE WHEN $3 = '' THEN '{}'::jsonb ELSE jsonb_build_object($2::text, $3::text) END)
		ON CONFLICT (user_id) DO UPDATE
		SET layout = EXCLUDED.layout, skins = helper_prefs.skins || EXCLUDED.skins, updated_at = now()`,
		userID, layout, skin)
	if err != nil {
		return fmt.Errorf("save helper prefs: %w", err)
	}
	return nil
}
