// Package scripts keeps players' helper scripts (assist.Script) in
// Postgres. A script is its owner's, in every game they play; owners
// are users today (owner_kind 'user') and may be orgs later.
package scripts

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mrdon/twvault/twmp/internal/assist"
)

// Who wrote a script: the player, or the model and the player saved it.
const (
	OriginPlayer = "player"
	OriginAI     = "ai"
)

// MaxPerOwner caps a player's scripts: the menu lists them all.
const MaxPerOwner = 50

var (
	ErrNotFound = errors.New("no such script")
	ErrTooMany  = errors.New("that's the most scripts one player keeps")
)

// Row is a script as stored.
type Row struct {
	ID          string
	Name        string
	Description string
	When        string
	Source      string
	Origin      string
	UpdatedAt   time.Time
}

// Store is every player's scripts.
type Store struct{ Pool *pgxpool.Pool }

const ownerUser = "user"

// List is a player's scripts by name.
func (s *Store) List(ctx context.Context, userID string) ([]Row, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id, name, description, when_cond, source, origin, updated_at
		FROM helper_scripts WHERE owner_kind = $1 AND owner_id = $2 ORDER BY lower(name), created_at`, ownerUser, userID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Row, error) {
		var x Row
		err := r.Scan(&x.ID, &x.Name, &x.Description, &x.When, &x.Source, &x.Origin, &x.UpdatedAt)
		return x, err
	})
}

// Get is one of a player's scripts; ErrNotFound for anyone else's.
func (s *Store) Get(ctx context.Context, userID, id string) (*Row, error) {
	var x Row
	err := s.Pool.QueryRow(ctx, `SELECT id, name, description, when_cond, source, origin, updated_at
		FROM helper_scripts WHERE id = $1 AND owner_kind = $2 AND owner_id = $3`, id, ownerUser, userID).
		Scan(&x.ID, &x.Name, &x.Description, &x.When, &x.Source, &x.Origin, &x.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &x, err
}

// Create saves a new script for a player, checked first.
func (s *Store) Create(ctx context.Context, userID, source, origin string) (string, error) {
	sc, err := assist.ParseScript(source)
	if err != nil {
		return "", err
	}
	// Count and insert under the owner's lock, so two saves at once
	// can't both see room for one more.
	var id string
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('helper_scripts:' || $1 || ':' || $2, 0))`,
			ownerUser, userID); err != nil {
			return err
		}
		err := tx.QueryRow(ctx, `INSERT INTO helper_scripts
			(owner_kind, owner_id, name, description, when_cond, source, origin, created_by)
			SELECT $1, $2, $3, $4, $5, $6, $7, $2
			WHERE (SELECT count(*) FROM helper_scripts WHERE owner_kind = $1 AND owner_id = $2) < $8
			RETURNING id`,
			ownerUser, userID, sc.Name, sc.Description, sc.When, source, origin, MaxPerOwner).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrTooMany
		}
		return err
	})
	return id, err
}

// Update replaces a player's script's source, checked first.
func (s *Store) Update(ctx context.Context, userID, id, source string) error {
	sc, err := assist.ParseScript(source)
	if err != nil {
		return err
	}
	tag, err := s.Pool.Exec(ctx, `UPDATE helper_scripts SET name = $4, description = $5, when_cond = $6,
		source = $7, updated_at = now() WHERE id = $1 AND owner_kind = $2 AND owner_id = $3`,
		id, ownerUser, userID, sc.Name, sc.Description, sc.When, source)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// Delete removes a player's script.
func (s *Store) Delete(ctx context.Context, userID, id string) error {
	tag, err := s.Pool.Exec(ctx, `DELETE FROM helper_scripts WHERE id = $1 AND owner_kind = $2 AND owner_id = $3`,
		id, ownerUser, userID)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// For is a player's scripts as the helper reads and saves them.
func (s *Store) For(userID string) assist.Scripts { return &owned{s, userID} }

type owned struct {
	s    *Store
	user string
}

func (o *owned) List(ctx context.Context) ([]assist.StoredScript, error) {
	rows, err := o.s.List(ctx, o.user)
	if err != nil {
		return nil, err
	}
	out := make([]assist.StoredScript, len(rows))
	for i, r := range rows {
		out[i] = assist.StoredScript{ID: r.ID, Source: r.Source}
	}
	return out, nil
}

// Save keeps a draft the model wrote and the player chose to save.
func (o *owned) Save(ctx context.Context, sc *assist.Script) (string, error) {
	return o.s.Create(ctx, o.user, sc.Source, OriginAI)
}
