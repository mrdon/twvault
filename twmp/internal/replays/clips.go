package replays

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mrdon/twvault/internal/clip"
)

// A clip is a range of one of a player's own turns that they chose in
// the replay viewer. It is stored as a highlight of kind KindClip, so it
// gets everything a tagged highlight has: its GIF (rendered for exactly
// the range), a share link, and publishing to the game. Like a published
// highlight, a published or shared clip shows only its own range (Window
// and GIF), opening on the screen as it stood at the clip's start.

// KindClip is the kind of a clip a player made.
const KindClip = "clip"

// MaxClip is the longest clip, on the game's clock. A GIF of more would
// be large, and a clip is for one moment, not a whole turn.
const MaxClip = 60 * time.Second

// MinClip is the shortest clip: less would be a still frame.
const MinClip = time.Second

// DefaultClip is the span the viewer chooses before the player does,
// and the span I or O opens when the other end is out of reach: about a
// highlight's (Lead before the moment, Tail after). Defaulting to
// MaxClip made every quick clip a minute long.
const DefaultClip = 15 * time.Second

// StartRange is the clip range the viewer opens with on rec: h's, when
// opened on a highlight, else DefaultClip from the turn's start; never
// more than MaxClip or past the turn's end.
func StartRange(rec *Recording, h *Highlight) (start, end int64) {
	end = DefaultClip.Milliseconds()
	if h != nil {
		start, end = h.StartMS, h.EndMS
	}
	return start, min(end, start+MaxClip.Milliseconds(), rec.DurationMS)
}

// MaxClipText caps a clip's title.
const MaxClipText = 80

// ErrRange is a clip range that isn't a usable part of its turn.
var ErrRange = errors.New("bad clip range")

// CheckRange reports whether [startMS, endMS] is a range a clip of rec
// may cover.
func CheckRange(rec *Recording, startMS, endMS int64) error {
	switch n := endMS - startMS; {
	case !rec.Tagged:
		return fmt.Errorf("%w: the turn isn't ready", ErrRange)
	case startMS < 0 || endMS > rec.DurationMS:
		return fmt.Errorf("%w: outside the turn", ErrRange)
	case n < MinClip.Milliseconds():
		return fmt.Errorf("%w: shorter than %v", ErrRange, MinClip)
	case n > MaxClip.Milliseconds():
		return fmt.Errorf("%w: longer than %v", ErrRange, MaxClip)
	}
	return nil
}

// NewClip saves a clip of rec for userID, who must be rec's player: a
// player clips only their own turns (fog of war). An empty text gets a
// plain title from the range. filters restyle its GIF (filters.go); the
// caller checks how long they make it (Service.ExportLength).
func NewClip(ctx context.Context, db *pgxpool.Pool, rec *Recording, userID string, startMS, endMS int64, text string,
	filters clip.Filters) (*Highlight, error) {
	if rec.UserID != userID {
		return nil, ErrNotFound
	}
	if err := CheckRange(rec, startMS, endMS); err != nil {
		return nil, err
	}
	text = strings.Join(strings.Fields(text), " ")
	for utf8.RuneCountInString(text) > MaxClipText {
		_, n := utf8.DecodeLastRuneInString(text)
		text = text[:len(text)-n]
	}
	if text == "" {
		text = fmt.Sprintf("Clip from your call, %s to %s", clock(startMS), clock(endMS))
	}
	var id string
	// Listed with the highlights by when it happened in the game.
	err := db.QueryRow(ctx, `INSERT INTO highlights
		(recording_id, universe_id, user_id, kind, text, seq, start_ms, at_ms, end_ms, created_at, filters)
		VALUES ($1, $2, $3, $4, $5, nextval('highlight_clip_seq'), $6, $6, $7, $8, $9) RETURNING id::text`,
		rec.ID, rec.UniverseID, rec.UserID, KindClip, text, startMS, endMS,
		rec.StartedAt.Add(ms(startMS)), filters.String()).Scan(&id)
	if err != nil {
		return nil, err
	}
	return GetHighlight(ctx, db, id)
}

func clock(ms int64) string {
	s := ms / 1000
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}
