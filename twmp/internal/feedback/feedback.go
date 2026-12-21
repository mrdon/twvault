// Package feedback keeps what a tester types into the box under the play
// page's terminal, with a snapshot of the page and the helper at that
// moment, for an agent to read later (docs/helper.md, "Feedback for
// agents"). The web app takes it from the play socket; `twmp feedback`
// reads it back.
package feedback

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Caps on one entry: the words, and everything else (state). The state
// holds the screen, the helper's View and its recent events, and maybe
// a picture of the terminal; more than this is a page gone wrong.
const (
	MaxBody  = 10_000
	MaxState = 1_500_000
)

// ErrTooBig means an entry is over its caps.
var ErrTooBig = errors.New("feedback too big")

// ErrEmpty means an entry has no words.
var ErrEmpty = errors.New("feedback is empty")

// Entry is one submission.
type Entry struct {
	ID         int64           `json:"id"`
	CreatedAt  time.Time       `json:"created_at"`
	UserID     string          `json:"user_id"`
	UniverseID string          `json:"universe_id,omitempty"`
	Layout     string          `json:"layout"`
	Skin       string          `json:"skin"`
	Body       string          `json:"body"`
	State      json.RawMessage `json:"state"`
	HandledAt  *time.Time      `json:"handled_at,omitempty"`
}

// Store keeps entries in Postgres (helper_feedback).
//
// Unlimited drops the per-player limits and the KeepPer pruning: a dev
// server, where a tester's spoken notes (Bridge's "feedback, ...")
// come thick and fast and none may be lost.
type Store struct {
	Pool      *pgxpool.Pool
	Unlimited bool
}

// Limits on one player's entries: how many a day and a minute
// (counted from the table, so they hold across restarts and instances),
// and how many are kept at all.
const (
	PerDay    = 10
	PerMinute = 3
	KeepPer   = 50
	// KeepHandledDays is how long a handled entry is kept.
	KeepHandledDays = 30
)

// ErrDailyLimit and ErrMinuteLimit mean the player has sent enough.
var (
	ErrDailyLimit  = errors.New("feedback: daily limit")
	ErrMinuteLimit = errors.New("feedback: minute limit")
)

// Add saves an entry and returns its id. It refuses a player over the
// limits, and prunes as it writes, since nothing runs while nobody
// plays: entries handled over KeepHandledDays ago go, and the player's
// oldest past KeepPer.
func (s *Store) Add(ctx context.Context, e Entry) (int64, error) {
	if e.Body == "" {
		return 0, ErrEmpty
	}
	if len(e.Body) > MaxBody || len(e.State) > MaxState {
		return 0, ErrTooBig
	}
	state := e.State
	if len(state) == 0 {
		state = json.RawMessage("{}")
	}
	var universe *string
	if e.UniverseID != "" {
		universe = &e.UniverseID
	}
	var id int64
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		// One player's sends in turn, so two at once can't both pass the count.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('helper_feedback:' || $1))`, e.UserID); err != nil {
			return err
		}
		var day, minute int
		if err := tx.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE created_at > now() - interval '1 minute')
			FROM helper_feedback WHERE user_id = $1 AND created_at > now() - interval '1 day'`, e.UserID).Scan(&day, &minute); err != nil {
			return err
		}
		switch {
		case s.Unlimited:
		case day >= PerDay:
			return ErrDailyLimit
		case minute >= PerMinute:
			return ErrMinuteLimit
		}
		if err := tx.QueryRow(ctx, `INSERT INTO helper_feedback (user_id, universe_id, layout, skin, body, state)
			VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
			e.UserID, universe, e.Layout, e.Skin, e.Body, state).Scan(&id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM helper_feedback WHERE handled_at < now() - make_interval(days => $1)`,
			KeepHandledDays); err != nil {
			return err
		}
		if s.Unlimited {
			return nil
		}
		_, err := tx.Exec(ctx, `DELETE FROM helper_feedback WHERE user_id = $1 AND id NOT IN
			(SELECT id FROM helper_feedback WHERE user_id = $1 ORDER BY id DESC LIMIT $2)`, e.UserID, KeepPer)
		return err
	})
	return id, err
}

// List is the newest entries first, without their state.
func (s *Store) List(ctx context.Context, limit int) ([]Entry, error) {
	list, err := s.Page(ctx, All, limit, 0)
	out := make([]Entry, len(list))
	for i, x := range list {
		out[i] = x.Entry
	}
	return out, err
}

// ErrNotFound means no entry has that id.
var ErrNotFound = errors.New("no such feedback")

// Get is one entry, state and all.
func (s *Store) Get(ctx context.Context, id int64) (Entry, error) {
	var e Entry
	err := s.Pool.QueryRow(ctx, `SELECT id, created_at, user_id, coalesce(universe_id::text, ''), layout, skin, body, state, handled_at
		FROM helper_feedback WHERE id = $1`, id).
		Scan(&e.ID, &e.CreatedAt, &e.UserID, &e.UniverseID, &e.Layout, &e.Skin, &e.Body, &e.State, &e.HandledAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return e, ErrNotFound
	}
	return e, err
}
