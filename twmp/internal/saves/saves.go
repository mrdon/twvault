// Package saves lists a game's saves and loads one (docs/server.md,
// "Saves"). Every call, rivals' slice and fast forward already saves
// the game as a write-once snapshot blob (package turns); a save is
// that blob plus a row in universe_snapshots, written in the same
// transaction that makes it the game's latest, holding what the
// database knew of the game's timeline then (state.go). Loading one
// makes it the game's latest again and puts that state back. Newer
// saves are kept, so a load can itself be undone by loading one.
package saves

import (
	"context"
	"errors"
	"regexp"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mrdon/twvault/twmp/internal/users"
)

// What saved the game.
const (
	Call    = "call"    // a player's call ended
	Salvage = "salvage" // a call a crashed or restarted server left was saved
	Rivals  = "rivals"  // the rivals played after a call
	Forward = "forward" // a player fast forwarded a day
	Bang    = "bang"    // the Big Bang made the game
)

var snapRE = regexp.MustCompile(`^universes/[^/]+/snap-(\d+)\.zip$`)

// Seq is the number of the save in key: a snapshot's, or 0 for the
// game's initial blob.
func Seq(key string) int {
	m := snapRE.FindStringSubmatch(key)
	if m == nil {
		return 0
	}
	n, _ := strconv.Atoi(m[1])
	return n
}

// Saved is a save to record.
type Saved struct {
	UniverseID, Key, Kind string
	UserID                string     // who played (or pressed), "" for none
	Day                   *time.Time // the game's date, if known
	From                  *int       // the save a load put back (load.go)
}

// Record writes s's row with the game's state as it stands in db, which
// should be the transaction that makes s.Key the game's latest. A
// second record of the same save (a Big Bang run again) replaces it.
func Record(ctx context.Context, db users.DB, s Saved) error {
	var user *string
	if s.UserID != "" {
		user = &s.UserID
	}
	_, err := db.Exec(ctx, `INSERT INTO universe_snapshots (universe_id, seq, blob_key, kind, user_id, game_day, state,
			loaded_from)
		VALUES ($1, $2, $3, $4, $5,
			coalesce($6::date, (SELECT current_date + day_offset FROM universes WHERE id = $1)), (`+captureSQL+`), $7)
		ON CONFLICT (universe_id, seq) DO UPDATE SET blob_key = EXCLUDED.blob_key, kind = EXCLUDED.kind,
			user_id = EXCLUDED.user_id, game_day = EXCLUDED.game_day, saved_at = now(), state = EXCLUDED.state,
			loaded_from = EXCLUDED.loaded_from`,
		s.UniverseID, Seq(s.Key), s.Key, s.Kind, user, s.Day, s.From)
	return err
}

// Judged records the game's state again for key once the referee has
// judged it, so the save keeps the progress toward the wins it led to.
// Only while key is still the game's latest: after a later save or a
// load, the state is someone else's.
func Judged(ctx context.Context, db users.DB, universeID, key string) error {
	_, err := db.Exec(ctx, `UPDATE universe_snapshots SET state = (`+captureSQL+`)
		WHERE universe_id = $1 AND blob_key = $2 AND state IS NOT NULL
		  AND EXISTS (SELECT 1 FROM universes WHERE id = $1 AND coalesce(latest_blob, initial_blob) = $2)`,
		universeID, key)
	return err
}

// HelpersKept records a player's new helper files (helperdata.Keep)
// with the game's current save. A call's notebook is kept as the call
// ends, around when its save is written: while the call (or its
// rivals) still holds the game, the current save may be the one before
// the call, which must not get notes from after it, so it is left to
// the call's own saves (Record, Judged), which take the helper files as
// they then stand.
func HelpersKept(ctx context.Context, db users.DB, universeID string) error {
	_, err := db.Exec(ctx, `UPDATE universe_snapshots SET state = jsonb_set(state, '{helpers}', `+helpersSQL+`)
		WHERE universe_id = $1 AND state IS NOT NULL
		  AND blob_key = (SELECT coalesce(latest_blob, initial_blob) FROM universes WHERE id = $1)
		  AND NOT EXISTS (SELECT 1 FROM universe_turns WHERE universe_id = $1)`, universeID)
	return err
}

// Save is one row of a game's list.
type Save struct {
	Seq      int
	Key      string
	Kind     string // "" for a save made before saves were recorded
	Who      string // the player's handle, "" if none or unknown
	Day      *time.Time
	SavedAt  *time.Time
	Label    string
	LoadedAt *time.Time
	// From is the save a load put back, of which this is the copy, and
	// FromAt when that was saved.
	From   *int
	FromAt *time.Time
	// Notebooks: loading it puts the players' helper files back too
	// (saves made before they were kept leave them as they are).
	Notebooks bool
	// Loadable: the save kept the game's state (saves made before
	// loading existed didn't).
	Loadable bool
	Current  bool // the game's latest state
}

// What tells in words what made the save.
func (s Save) What() string {
	switch s.Kind {
	case Call:
		return "Call"
	case Salvage:
		return "Call, saved after a server restart"
	case Rivals:
		return "Rivals' moves"
	case Forward:
		return "Fast forward"
	case Bang:
		return "Big Bang"
	}
	return "Call"
}

// ErrNotFound: no such save.
var ErrNotFound = errors.New("there's no such save")

// Get returns one save of the game.
func Get(ctx context.Context, db users.DB, universeID string, seq int) (Save, error) {
	list, err := query(ctx, db, universeID, `AND s.seq = $2`, seq)
	if err != nil {
		return Save{}, err
	}
	if len(list) == 0 {
		return Save{}, ErrNotFound
	}
	return list[0], nil
}

// List returns the game's recorded saves, newest first: at most limit,
// older than seq before if it is above 0.
func List(ctx context.Context, db users.DB, universeID string, before, limit int) ([]Save, error) {
	if before <= 0 {
		before = int(^uint32(0) >> 1)
	}
	return query(ctx, db, universeID, `AND s.seq < $2 ORDER BY s.seq DESC LIMIT $3`, before, limit)
}

func query(ctx context.Context, db users.DB, universeID, tail string, args ...any) ([]Save, error) {
	rows, err := db.Query(ctx, `SELECT s.seq, s.blob_key, s.kind, coalesce(h.handle, ''), s.game_day, s.saved_at,
			coalesce(s.label, ''), s.loaded_at, s.loaded_from,
			(SELECT f.saved_at FROM universe_snapshots f WHERE f.universe_id = s.universe_id AND f.seq = s.loaded_from),
			coalesce(s.state ? 'helpers', false), s.state IS NOT NULL,
			s.blob_key = coalesce(u.latest_blob, u.initial_blob)
		FROM universe_snapshots s JOIN universes u ON u.id = s.universe_id
		LEFT JOIN users h ON h.id = s.user_id
		WHERE s.universe_id = $1 `+tail, append([]any{universeID}, args...)...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Save, error) {
		var s Save
		err := r.Scan(&s.Seq, &s.Key, &s.Kind, &s.Who, &s.Day, &s.SavedAt, &s.Label, &s.LoadedAt, &s.From, &s.FromAt,
			&s.Notebooks, &s.Loadable, &s.Current)
		return s, err
	})
}

// Earlier lists the game's snapshots saved before saves were recorded,
// newest first, from keys (its snapshot blobs) and who played each call
// that was recorded (turn_recordings). They can't be loaded.
func Earlier(ctx context.Context, db users.DB, universeID string, keys []string) ([]Save, error) {
	var known []int
	if err := db.QueryRow(ctx, `SELECT coalesce(array_agg(seq), '{}') FROM universe_snapshots WHERE universe_id = $1`,
		universeID).Scan(&known); err != nil {
		return nil, err
	}
	have := map[int]bool{}
	for _, n := range known {
		have[n] = true
	}
	var current string
	if err := db.QueryRow(ctx, `SELECT coalesce(latest_blob, initial_blob, '') FROM universes WHERE id = $1`,
		universeID).Scan(&current); err != nil {
		return nil, err
	}
	var out []Save
	for i := len(keys) - 1; i >= 0; i-- {
		seq := Seq(keys[i])
		if seq == 0 || have[seq] {
			continue
		}
		s := Save{Seq: seq, Key: keys[i], Current: keys[i] == current}
		err := db.QueryRow(ctx, `SELECT coalesce(h.handle, ''), r.ended_at FROM turn_recordings r
			LEFT JOIN users h ON h.id = r.user_id WHERE r.universe_id = $1 AND r.snapshot_seq = $2 LIMIT 1`,
			universeID, seq).Scan(&s.Who, &s.SavedAt)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		out = append(out, s)
	}
	return out, nil
}

// MaxLabel is the longest label, in characters.
const MaxLabel = 60

// ErrLabel: a label too long.
var ErrLabel = errors.New("keep the label to 60 characters")

// SetLabel names a save ("" clears it), so the owner can find it.
func SetLabel(ctx context.Context, db users.DB, universeID string, seq int, label string) error {
	if len([]rune(label)) > MaxLabel {
		return ErrLabel
	}
	var l *string
	if label != "" {
		l = &label
	}
	tag, err := db.Exec(ctx, `UPDATE universe_snapshots SET label = $3,
			labelled_at = CASE WHEN $3::text IS NULL THEN NULL ELSE now() END
		WHERE universe_id = $1 AND seq = $2`, universeID, seq, l)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// After lists the saves made after seq (by time), newest first: what a
// load of seq undoes, for the page that asks first.
func After(ctx context.Context, db users.DB, universeID string, seq int) ([]Save, error) {
	return query(ctx, db, universeID, `AND s.saved_at > (SELECT saved_at FROM universe_snapshots
		WHERE universe_id = $1 AND seq = $2) ORDER BY s.saved_at DESC`, seq)
}
