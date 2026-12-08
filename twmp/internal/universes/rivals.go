package universes

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mrdon/twvault/twmp/internal/rivals"
	"github.com/mrdon/twvault/twmp/internal/users"
)

// Computer rivals (docs/server.md, "Rivals"): a creator adds them when
// making the game, and they are fixed from then on. This is their
// storage and checks; package rivalplay plays them.

// MaxRivals is the most rivals a game may have (the table's slots too).
const MaxRivals = 10

// Rival is one computer rival in a game.
type Rival struct {
	Slot   int    // 0-based, in the order they were added
	Name   string // its trader name
	Preset string // a rivals.Presets key
	Dials  Dials
	// LastRunAt is when its rolling-turns grant was last counted up to;
	// nil before its first run.
	LastRunAt *time.Time
	// LastErrorAt is when its last slice failed; nil if it didn't.
	LastErrorAt *time.Time
}

// Dials are the persona's dials a creator may set, each 0-10; nil
// keeps the preset's.
type Dials struct {
	Boldness, Forgiveness, Loyalty, Chattiness *int
}

// Persona is the rival's preset with its dials applied.
func (r Rival) Persona() rivals.Persona {
	p := rivals.Presets[r.Preset]
	for _, d := range []struct {
		v   *int
		dst *int
	}{{r.Dials.Boldness, &p.Boldness}, {r.Dials.Forgiveness, &p.Forgiveness},
		{r.Dials.Loyalty, &p.Loyalty}, {r.Dials.Chattiness, &p.Chattiness}} {
		if d.v != nil {
			*d.dst = *d.v
		}
	}
	return p
}

// RivalPresets are the presets a rival may start from, sorted, so the
// form lists them the same way every time.
func RivalPresets() []string { return slices.Sorted(maps.Keys(rivals.Presets)) }

var (
	ErrTooManyRivals = fmt.Errorf("a game can have at most %d rivals", MaxRivals)
	ErrRivalName     = errors.New("rival names follow the handle rules: 2 to 20 letters, digits, spaces, dashes, dots or underscores, starting with a letter")
	ErrRivalTwice    = errors.New("two rivals can't share a name")
	ErrRivalPreset   = errors.New("choose a preset for each rival")
	ErrRivalDial     = errors.New("a rival's dials go from 0 to 10")
	// ErrRivalIsYou: a rival named as the creator's trader would be the
	// same trader in the game, which knows traders only by name.
	ErrRivalIsYou = errors.New("a rival can't have your trader name")
	// ErrRivalNamed: joining a game where a rival has the player's
	// trader name.
	ErrRivalNamed = errors.New("a computer rival in this game trades under your name; change your handle to join")
)

// CheckRivals validates the rivals, tidying each name and numbering the
// slots in order. Names follow the rules a player's handle does, since
// a handle becomes a trader name the same way, and are unique ignoring
// case, as 1.03d finds a trader.
func CheckRivals(rs []Rival) error {
	if len(rs) > MaxRivals {
		return ErrTooManyRivals
	}
	seen := map[string]bool{}
	for i := range rs {
		r := &rs[i]
		r.Slot = i
		name, err := users.NormalizeHandle(r.Name)
		if errors.Is(err, users.ErrHandleReserved) {
			return fmt.Errorf("%q is a reserved name", strings.TrimSpace(r.Name))
		}
		if err != nil {
			return ErrRivalName
		}
		r.Name = name
		if seen[strings.ToLower(name)] {
			return ErrRivalTwice
		}
		seen[strings.ToLower(name)] = true
		if _, ok := rivals.Presets[r.Preset]; !ok {
			return ErrRivalPreset
		}
		for _, d := range []*int{r.Dials.Boldness, r.Dials.Forgiveness, r.Dials.Loyalty, r.Dials.Chattiness} {
			if d != nil && (*d < 0 || *d > 10) {
				return ErrRivalDial
			}
		}
	}
	return nil
}

// insertRivals adds a new game's rivals, after checking none has its
// creator's trader name.
func insertRivals(ctx context.Context, db users.DB, universeID, ownerID string, rs []Rival) error {
	if len(rs) == 0 {
		return nil
	}
	var owner string
	if err := db.QueryRow(ctx, `SELECT trader_name_of($1)`, ownerID).Scan(&owner); err != nil {
		return err
	}
	for _, r := range rs {
		if strings.EqualFold(r.Name, owner) {
			return ErrRivalIsYou
		}
		if _, err := db.Exec(ctx, `INSERT INTO universe_rivals
			(universe_id, slot, name, preset, boldness, forgiveness, loyalty, chattiness)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`, universeID, r.Slot, r.Name, r.Preset,
			r.Dials.Boldness, r.Dials.Forgiveness, r.Dials.Loyalty, r.Dials.Chattiness); err != nil {
			return err
		}
	}
	return nil
}

// Rivals are the game's rivals, by slot.
func Rivals(ctx context.Context, db users.DB, universeID string) ([]Rival, error) {
	rows, err := db.Query(ctx, `SELECT slot, name, preset, boldness, forgiveness, loyalty, chattiness, last_run_at,
			last_error_at
		FROM universe_rivals WHERE universe_id = $1 ORDER BY slot`, universeID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Rival, error) {
		var r Rival
		err := row.Scan(&r.Slot, &r.Name, &r.Preset, &r.Dials.Boldness, &r.Dials.Forgiveness,
			&r.Dials.Loyalty, &r.Dials.Chattiness, &r.LastRunAt, &r.LastErrorAt)
		return r, err
	})
}

// RivalCounts is how many rivals each of the given games has; games
// without any are left out.
func RivalCounts(ctx context.Context, db users.DB, universeIDs []string) (map[string]int, error) {
	rows, err := db.Query(ctx, `SELECT universe_id::text, count(*) FROM universe_rivals
		WHERE universe_id::text = ANY($1) GROUP BY universe_id`, universeIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var id string
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			return nil, err
		}
		out[id] = n
	}
	return out, rows.Err()
}
