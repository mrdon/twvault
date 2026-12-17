package replays

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrNotFound: no such recording or highlight (or not this player's).
var ErrNotFound = errors.New("not found")

// Recording is a turn's recording as stored.
type Recording struct {
	ID, UniverseID, UserID string
	SnapshotSeq            int
	Key                    string
	Bytes                  int64
	StartedAt, EndedAt     time.Time
	ScreenKey              string // "" until tagged
	DurationMS             int64
	Tagged                 bool
	TagError               string
	Player                 string // the player's handle
}

// Highlight is a tagged moment as stored.
type Highlight struct {
	ID, RecordingID, UniverseID, UserID string
	Kind, Text                          string
	Seq                                 int64
	StartMS, AtMS, EndMS                int64
	CreatedAt                           time.Time
	GIFKey                              string
	Shared                              bool
	// ShareToken is the share link's token, kept so its player can copy
	// the link again (share.go). "" if not shared, or if the link was
	// made before tokens were kept.
	ShareToken string
	Published  bool // shown to the game (publish.go)
	// Filters restyle the clip's GIF, as its player chose them when
	// saving it (clip.Filters' text form; "" none).
	Filters string
	// Value is how big the moment was (Moment.Value), 0 unknown.
	Value int64
	// Filled by lookups that join them.
	Player, Game string
	PublishedAt  time.Time // filled by Published
}

const recCols = `r.id::text, r.universe_id::text, r.user_id::text, r.snapshot_seq, r.recording_key, r.bytes,
	r.started_at, r.ended_at, coalesce(r.screen_key, ''), coalesce(r.duration_ms, 0), r.tagged_at IS NOT NULL,
	coalesce(r.tag_error, ''), coalesce(nullif(u.handle, ''), u.display_name, '')`

func scanRec(row pgx.Row) (*Recording, error) {
	var r Recording
	err := row.Scan(&r.ID, &r.UniverseID, &r.UserID, &r.SnapshotSeq, &r.Key, &r.Bytes, &r.StartedAt, &r.EndedAt,
		&r.ScreenKey, &r.DurationMS, &r.Tagged, &r.TagError, &r.Player)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &r, err
}

// GetRecording loads a recording.
func GetRecording(ctx context.Context, db *pgxpool.Pool, id string) (*Recording, error) {
	return scanRec(db.QueryRow(ctx, `SELECT `+recCols+` FROM turn_recordings r JOIN users u ON u.id = r.user_id
		WHERE r.id::text = $1`, id))
}

// Recordings lists a player's recordings in a universe, newest first.
func Recordings(ctx context.Context, db *pgxpool.Pool, universeID, userID string, limit int) ([]*Recording, error) {
	rows, err := db.Query(ctx, `SELECT `+recCols+` FROM turn_recordings r JOIN users u ON u.id = r.user_id
		WHERE r.universe_id = $1 AND r.user_id = $2 ORDER BY r.ended_at DESC LIMIT $3`, universeID, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Recording
	for rows.Next() {
		r, err := scanRec(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

const hlCols = `h.id::text, h.recording_id::text, h.universe_id::text, h.user_id::text, h.kind, h.text, h.seq,
	h.start_ms, h.at_ms, h.end_ms, h.created_at, coalesce(h.gif_key, ''), h.share_hash IS NOT NULL,
	h.published_at IS NOT NULL, coalesce(nullif(p.handle, ''), p.display_name, ''), g.name,
	coalesce(h.share_token, ''), h.filters, h.value`

const hlFrom = ` FROM highlights h JOIN users p ON p.id = h.user_id JOIN universes g ON g.id = h.universe_id `

// LengthMS is how long the highlight's clip runs on the game's clock.
func (h *Highlight) LengthMS() int64 { return h.EndMS - h.StartMS }

// dest is where a row of hlCols scans to, then any extra columns.
func (h *Highlight) dest(extra ...any) []any {
	return append([]any{&h.ID, &h.RecordingID, &h.UniverseID, &h.UserID, &h.Kind, &h.Text, &h.Seq,
		&h.StartMS, &h.AtMS, &h.EndMS, &h.CreatedAt, &h.GIFKey, &h.Shared, &h.Published, &h.Player, &h.Game,
		&h.ShareToken, &h.Filters, &h.Value}, extra...)
}

func scanHL(row pgx.Row) (*Highlight, error) {
	var h Highlight
	err := row.Scan(h.dest()...)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &h, err
}

// GetHighlight loads a highlight.
func GetHighlight(ctx context.Context, db *pgxpool.Pool, id string) (*Highlight, error) {
	return scanHL(db.QueryRow(ctx, `SELECT `+hlCols+hlFrom+`WHERE h.id::text = $1`, id))
}

// SharedHighlight finds the highlight a share link's token hash names.
func SharedHighlight(ctx context.Context, db *pgxpool.Pool, hash []byte) (*Highlight, error) {
	return scanHL(db.QueryRow(ctx, `SELECT `+hlCols+hlFrom+`WHERE h.share_hash = $1`, hash))
}

// Highlights lists a player's highlights in a universe, newest first.
func Highlights(ctx context.Context, db *pgxpool.Pool, universeID, userID string, limit int) ([]*Highlight, error) {
	rows, err := db.Query(ctx, `SELECT `+hlCols+hlFrom+`WHERE h.universe_id = $1 AND h.user_id = $2
		ORDER BY h.created_at DESC, h.at_ms DESC LIMIT $3`, universeID, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Highlight
	for rows.Next() {
		h, err := scanHL(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// SetShare gives a highlight a share link with token, replacing any it
// had, or with "" revokes it. Only the highlight's own player may:
// userID must match.
func SetShare(ctx context.Context, db *pgxpool.Pool, id, userID, token string) error {
	var hash []byte
	var tok *string
	if token != "" {
		hash, tok = HashShareToken(token), &token
	}
	tag, err := db.Exec(ctx, `UPDATE highlights SET share_hash = $3, share_token = $4,
		shared_at = CASE WHEN $3::bytea IS NULL THEN NULL ELSE now() END
		WHERE id::text = $1 AND user_id = $2`, id, userID, hash, tok)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// setGIF notes the GIF blob rendered for the highlight as it stands now;
// one rendered for other filters or by an older renderer is replaced.
func setGIF(ctx context.Context, db *pgxpool.Pool, id, key string) error {
	_, err := db.Exec(ctx, `UPDATE highlights SET gif_key = $2 WHERE id::text = $1`, id, key)
	return err
}
