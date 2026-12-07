package feedback

import (
	"context"
	"encoding/base64"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
)

// Which entries a listing shows: handled_at NULL is open, an entry not
// yet fixed or dismissed.
type Which string

const (
	All     Which = ""
	Open    Which = "open"
	Handled Which = "handled"
)

func (w Which) where() string {
	switch w {
	case Open:
		return "WHERE f.handled_at IS NULL"
	case Handled:
		return "WHERE f.handled_at IS NOT NULL"
	}
	return ""
}

// Summary is an entry as a listing shows it: no state but the call flag,
// with the player's handle and the game's name joined in.
type Summary struct {
	Entry
	Player    string // handle, or display name; "" if neither
	Game      string // "" when the game is gone or there was none
	Connected bool   // state.connected: the page's call was up
}

// Page is entries newest first, offset entries in.
func (s *Store) Page(ctx context.Context, which Which, limit, offset int) ([]Summary, error) {
	rows, err := s.Pool.Query(ctx, `SELECT f.id, f.created_at, f.user_id, coalesce(f.universe_id::text, ''),
			f.layout, f.skin, f.body, f.handled_at, coalesce(u.handle, u.display_name, ''), coalesce(g.name, ''),
			coalesce(f.state->'connected' = 'true'::jsonb, false)
		FROM helper_feedback f
		JOIN users u ON u.id = f.user_id
		LEFT JOIN universes g ON g.id = f.universe_id
		`+which.where()+`
		ORDER BY f.id DESC LIMIT $1 OFFSET $2`, limit, offset)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Summary, error) {
		var x Summary
		err := r.Scan(&x.ID, &x.CreatedAt, &x.UserID, &x.UniverseID, &x.Layout, &x.Skin, &x.Body,
			&x.HandledAt, &x.Player, &x.Game, &x.Connected)
		return x, err
	})
}

// CountOpen is how many entries are waiting to be handled.
func (s *Store) CountOpen(ctx context.Context) (int, error) {
	var n int
	err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM helper_feedback WHERE handled_at IS NULL`).Scan(&n)
	return n, err
}

// SetHandled marks an entry handled (now) or open again. Marking it
// handled twice keeps the first time.
func (s *Store) SetHandled(ctx context.Context, id int64, handled bool) error {
	q := `UPDATE helper_feedback SET handled_at = NULL WHERE id = $1`
	if handled {
		q = `UPDATE helper_feedback SET handled_at = coalesce(handled_at, now()) WHERE id = $1`
	}
	tag, err := s.Pool.Exec(ctx, q, id)
	if err == nil && tag.RowsAffected() == 0 {
		err = ErrNotFound
	}
	return err
}

// ErrNoPicture means the entry has no picture of the terminal (off the
// play page, or it was too big to send).
var ErrNoPicture = errors.New("no picture")

// Picture is the entry's terminal picture as PNG bytes, decoded from the
// data URL the page sent (state.picture).
func (s *Store) Picture(ctx context.Context, id int64) ([]byte, error) {
	var url string
	err := s.Pool.QueryRow(ctx, `SELECT coalesce(state->>'picture', '') FROM helper_feedback WHERE id = $1`, id).Scan(&url)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return DecodePicture(url)
}

// DecodePicture turns a "data:image/png;base64,..." URL into PNG bytes.
// Only PNG: the bytes are served as image/png to a sysop's browser.
func DecodePicture(url string) ([]byte, error) {
	data, ok := strings.CutPrefix(url, "data:image/png;base64,")
	if !ok {
		return nil, ErrNoPicture
	}
	png, err := base64.StdEncoding.DecodeString(data)
	if err != nil || !strings.HasPrefix(string(png), "\x89PNG\r\n\x1a\n") {
		return nil, ErrNoPicture
	}
	return png, nil
}
