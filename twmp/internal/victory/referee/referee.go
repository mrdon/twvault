// Package referee keeps score in TW Kelvin games. At each census of a
// game's files (after a turn is saved, and after the nightly
// maintenance a turn ran), it measures every member's trader toward the
// wins that are on, tells everyone of warnings and wins, and ends a game
// that is won. On a game's end date it settles who finished ahead. The
// rules themselves are victory's.
//
// The census reads every trader's records, so what it learns is
// server-private: it decides wins and goes into bulletins that never say
// where anything is.
package referee

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mrdon/twvault/twmp/internal/turns"
	"github.com/mrdon/twvault/twmp/internal/victory"
)

// Referee is a turns.Referee.
type Referee struct {
	Pool *pgxpool.Pool
}

var _ turns.Referee = (*Referee)(nil)

// Counted judges a census. A game without rules has nothing to judge,
// and one already over nothing more.
func (r *Referee) Counted(ctx context.Context, c turns.Count) error {
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	// The universe's row serialises the referee's work on one game with
	// the end date's settling.
	var rules *victory.Rules
	var ended *time.Time
	err = tx.QueryRow(ctx, `SELECT victory, ended_at FROM universes WHERE id = $1 FOR UPDATE`, c.UniverseID).
		Scan(&rules, &ended)
	if err != nil || rules == nil || ended != nil || c.Census == nil {
		return err
	}
	ms, err := members(ctx, tx, c.UniverseID, c.UserID)
	if err != nil {
		return err
	}
	for _, m := range ms {
		p, ok := c.Census.Player(m.handle)
		if !ok {
			continue // no trader yet, or deleted by the game
		}
		won, err := judge(ctx, tx, c.UniverseID, m, *rules, victory.StandingOf(c.Census, p), c.At)
		if err != nil {
			return err
		}
		if won {
			break
		}
	}
	return tx.Commit(ctx)
}

// judge checks one member's standing; it reports whether they won.
func judge(ctx context.Context, tx pgx.Tx, universeID string, m member, rules victory.Rules,
	st victory.Standing, at time.Time) (bool, error) {
	states, err := loadStates(ctx, tx, universeID, m.id)
	if err != nil {
		return false, err
	}
	progress, next, evs := victory.Check(rules, st, at, states)
	for _, p := range progress {
		if err := saveProgress(ctx, tx, universeID, m.id, p, next[p.Win], st.Wealth()); err != nil {
			return false, err
		}
	}
	for _, ev := range evs {
		text := victory.Bulletin(ev, m.handle)
		if err := bulletin(ctx, tx, universeID, m.id, ev.Target.Win, ev.Kind, text); err != nil {
			return false, err
		}
		if ev.Kind == victory.Won {
			return true, end(ctx, tx, universeID, m.id, ev.Target.Win, "won", 1, text)
		}
	}
	return false, nil
}
