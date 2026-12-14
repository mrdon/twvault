// Package sitecfg holds server-wide settings that admins can change while
// the server runs, Django-admin style. Each setting is defined once here;
// its value is, in order: what an admin set (the site_settings table),
// its environment variable, or its built-in default. Changes go through
// internal/admin so they are audited.
package sitecfg

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mrdon/twvault/twmp/internal/users"
)

// Keys of the settings.
const (
	GameRetentionDays = "game_retention_days"
	MaxGamesPerUser   = "max_games_per_user"
	MaxGames          = "max_games"
	RivalTurns        = "rival_turns_per_slice"
	RivalSliceSeconds = "rival_slice_seconds"
	AsksPerDay        = "script_asks_per_day"
	AskTokensPerDay   = "script_ask_tokens_per_day"
	QuestionsPerDay   = "game_questions_per_day"
)

// Def describes one whole-number setting.
type Def struct {
	Key     string
	Name    string
	Help    string
	Unit    string
	Env     string // environment variable that sets it at boot
	Default int
	Min     int
	Max     int
}

// Defs lists every setting, in the order the console shows them.
var Defs = []Def{
	{Key: GameRetentionDays, Name: "Delete idle games after", Unit: "days", Env: "TWMP_GAME_RETENTION_DAYS",
		Help:    "Games nobody has created, banged, joined or played in this long are deleted with their files. 0 keeps them forever.",
		Default: 14, Min: 0, Max: 3650},
	{Key: MaxGamesPerUser, Name: "Games per user", Unit: "games", Env: "TWMP_MAX_GAMES_PER_USER",
		Help:    "How many games one person can own at once. 0 means no limit.",
		Default: 3, Min: 0, Max: 1000},
	{Key: MaxGames, Name: "Games on the server", Unit: "games", Env: "TWMP_MAX_GAMES",
		Help:    "How many games can exist across everyone. 0 means no limit.",
		Default: 1000, Min: 0, Max: 1000000},
	// Rivals play only around a human's call (docs/server.md,
	// "Rivals"): a short slice before a game day's first call, which the
	// player waits on, and the rest of their day after it. These bound
	// the short slice; the rest is bounded by the game's own turns.
	{Key: RivalTurns, Name: "Rival turns before a call", Unit: "turns", Env: "TWMP_RIVAL_TURNS",
		Help:    "The most game turns each computer rival plays before a player's first call of a game day, while the player waits. They play the rest of their day after the call. 0 stops rivals playing.",
		Default: 100, Min: 0, Max: 1000},
	{Key: RivalSliceSeconds, Name: "Time for rivals before a call", Unit: "seconds", Env: "TWMP_RIVAL_SLICE_SECONDS",
		Help:    "How long all of a game's rivals may play before a player's first call of a game day, while the player waits. Rivals that don't fit play their day after the call.",
		Default: 10, Min: 1, Max: 300},
	// Ask runs on each player's own Claude key: these keep one player
	// from spending it on much more than scripts (docs/helper-scripts.md).
	{Key: AsksPerDay, Name: "Script asks per player a day", Unit: "asks", Env: "TWMP_ASKS_PER_DAY",
		Help:    "How many times a day one player can ask Claude to write or change a script. Days are UTC. 0 means no limit.",
		Default: 30, Min: 0, Max: 10000},
	{Key: AskTokensPerDay, Name: "Script tokens per player a day", Unit: "tokens", Env: "TWMP_ASK_TOKENS_PER_DAY",
		Help:    "No new script asks or game questions once a player's asks and questions today have used this many tokens (input and output as Claude reports them; cache reads count a tenth). 0 means no limit.",
		Default: 1000000, Min: 0, Max: 100000000},
	{Key: QuestionsPerDay, Name: "Game questions per player a day", Unit: "questions", Env: "TWMP_QUESTIONS_PER_DAY",
		Help:    "How many times a day one player can ask Claude about the game (the helper's Ask about the game). Days are UTC. 0 means no limit.",
		Default: 50, Min: 0, Max: 10000},
}

// ErrUnknown means no setting has that key.
var ErrUnknown = errors.New("no such setting")

// Lookup finds a setting's definition.
func Lookup(key string) (Def, bool) {
	for _, d := range Defs {
		if d.Key == key {
			return d, true
		}
	}
	return Def{}, false
}

// Check reports whether v is allowed.
func (d Def) Check(v int) error {
	if v < d.Min || v > d.Max {
		return fmt.Errorf("%s must be between %d and %d", d.Name, d.Min, d.Max)
	}
	return nil
}

// FromEnv reads the settings' environment variables, returning only the
// ones that are set. lookup is os.Getenv in production.
func FromEnv(lookup func(string) string) (map[string]int, error) {
	out := map[string]int{}
	var errs []error
	for _, d := range Defs {
		v := lookup(d.Env)
		if v == "" {
			continue
		}
		n, err := strconv.Atoi(v)
		if err == nil {
			err = d.Check(n)
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("%s %q: must be a whole number from %d to %d", d.Env, v, d.Min, d.Max))
			continue
		}
		out[d.Key] = n
	}
	return out, errors.Join(errs...)
}

// Sources of a setting's value.
const (
	SourceDefault = "default"
	SourceEnv     = "environment"
	SourceAdmin   = "admin"
)

// Value is a setting with where its current value comes from.
type Value struct {
	Def
	Value     int
	Source    string
	Fallback  int // the value a reset would go back to
	UpdatedAt *time.Time
	UpdatedBy string // handle of the admin who set it
}

// Store reads settings. Env holds the values set by environment variables.
type Store struct {
	DB  users.DB
	Env map[string]int
}

func (s *Store) fallback(d Def) (int, string) {
	if v, ok := s.Env[d.Key]; ok {
		return v, SourceEnv
	}
	return d.Default, SourceDefault
}

// Int returns a setting's current value. It reads the database each time,
// so a change applies at once on every server process.
func (s *Store) Int(ctx context.Context, key string) (int, error) {
	d, ok := Lookup(key)
	if !ok {
		return 0, fmt.Errorf("%w: %s", ErrUnknown, key)
	}
	var v int
	err := s.DB.QueryRow(ctx, `SELECT value FROM site_settings WHERE key = $1`, key).Scan(&v)
	if errors.Is(err, pgx.ErrNoRows) {
		v, _ = s.fallback(d)
		return v, nil
	}
	return v, err
}

// All returns every setting with its current value and source.
func (s *Store) All(ctx context.Context) ([]Value, error) {
	rows, err := s.DB.Query(ctx, `SELECT st.key, st.value, st.updated_at, coalesce(u.handle, '')
		FROM site_settings st LEFT JOIN users u ON u.id = st.updated_by`)
	if err != nil {
		return nil, err
	}
	type row struct {
		Key   string
		Value int
		At    time.Time
		By    string
	}
	set, err := pgx.CollectRows(rows, pgx.RowToStructByPos[row])
	if err != nil {
		return nil, err
	}
	var out []Value
	for _, d := range Defs {
		fb, src := s.fallback(d)
		v := Value{Def: d, Value: fb, Source: src, Fallback: fb}
		for _, r := range set {
			if r.Key == d.Key {
				at := r.At
				v.Value, v.Source, v.UpdatedAt, v.UpdatedBy = r.Value, SourceAdmin, &at, r.By
			}
		}
		out = append(out, v)
	}
	return out, nil
}

// Set stores an admin's value, or clears it when v is nil so the setting
// falls back to its environment variable or default. Use admin.SetSetting,
// which audits the change, rather than calling this directly.
func Set(ctx context.Context, db users.DB, key string, v *int, actor *string) error {
	d, ok := Lookup(key)
	if !ok {
		return fmt.Errorf("%w: %s", ErrUnknown, key)
	}
	if v == nil {
		_, err := db.Exec(ctx, `DELETE FROM site_settings WHERE key = $1`, key)
		return err
	}
	if err := d.Check(*v); err != nil {
		return err
	}
	_, err := db.Exec(ctx, `INSERT INTO site_settings (key, value, updated_by) VALUES ($1, $2, $3)
		ON CONFLICT (key) DO UPDATE SET value = $2, updated_at = now(), updated_by = $3`, key, *v, actor)
	return err
}
