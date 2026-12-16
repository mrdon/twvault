package victory

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/internal/tw103d/census"
	"github.com/mrdon/twvault/twmp/internal/saves"
)

// The referee keeps score. At each census of a game's files (when turns
// shows it the game: after a turn is saved, and after the nightly
// maintenance a turn ran), it measures every member's trader toward the
// wins that are on, tells everyone of warnings and wins, and ends a game
// that is won. On a game's end date it settles who finished ahead.
//
// The census reads every trader's records, so what it learns is
// server-private: it decides wins and goes into bulletins that never say
// where anything is.

// settleEvery is how often games past their end date are looked for.
const settleEvery = 5 * time.Minute

// Referee is the referee: turns' (a turns.Referee).
type Referee struct {
	Pool *pgxpool.Pool
}

// Start returns the referee, settling games past their end date until
// ctx ends.
func Start(ctx context.Context, pool *pgxpool.Pool) *Referee {
	r := &Referee{Pool: pool}
	r.StartSettling(ctx, settleEvery)
	return r
}

// Count is a census of a universe's files, to judge.
type Count struct {
	UniverseID string
	// UserID is the member whose turn took it.
	UserID string
	Census *census.Census
	// Records are the traders' records beyond the census, for the
	// end-of-game stats' history (stats_history.go); nil for none.
	Records []census.Record
	At      time.Time
}

// Look takes the census of the game in dir now, while the files hold
// the moment turns is showing; the judgement it returns judges it once
// the turn is saved. A census that fails loses only the check.
func (r *Referee) Look(dir, universeID, userID string, at time.Time) func(context.Context) error {
	c, err := census.Read(dir)
	if err != nil {
		log.Error("twmp: census", "universe", universeID, "err", err)
		return nil
	}
	recs, err := census.ReadRecords(dir)
	if err != nil {
		log.Error("twmp: census records", "universe", universeID, "err", err)
	}
	return func(ctx context.Context) error {
		return r.Counted(ctx, Count{UniverseID: universeID, UserID: userID, Census: c, Records: recs, At: at})
	}
}

// Counted judges a census, and keeps it in the game's history for the
// end-of-game stats. A game without rules has nothing to judge, and one
// already over nothing more (its history still grows, should play go
// on).
func (r *Referee) Counted(ctx context.Context, c Count) error {
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	// The universe's row serialises the referee's work on one game with
	// the end date's settling.
	var rules *Rules
	var ended *time.Time
	var key string
	err = tx.QueryRow(ctx, `SELECT victory, ended_at, coalesce(latest_blob, initial_blob, '') FROM universes
		WHERE id = $1 FOR UPDATE`, c.UniverseID).Scan(&rules, &ended, &key)
	if err != nil || rules == nil || c.Census == nil {
		return err
	}
	// The judgement runs once the save it looked at is the game's latest
	// (turns.Referee), so that is the save the census belongs to.
	keep(ctx, tx, c, saves.Seq(key))
	if ended != nil {
		return tx.Commit(ctx)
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
		won, err := judge(ctx, tx, c.UniverseID, m, *rules, StandingOf(c.Census, p), c.At)
		if err != nil {
			return err
		}
		if won {
			break
		}
	}
	return tx.Commit(ctx)
}

// keep records census c in the history; failing loses only the
// history row, never the judgement.
func keep(ctx context.Context, tx pgx.Tx, c Count, seq int) {
	sp, err := tx.Begin(ctx)
	if err == nil {
		err = recordHistory(ctx, sp, c.UniverseID, seq, c.Census, c.Records, false)
		if err == nil {
			err = sp.Commit(ctx)
		} else {
			sp.Rollback(ctx)
		}
	}
	if err != nil {
		log.Error("twmp: census history", "universe", c.UniverseID, "err", err)
	}
}

// judge checks one member's standing; it reports whether they won.
func judge(ctx context.Context, tx pgx.Tx, universeID string, m member, rules Rules,
	st Standing, at time.Time) (bool, error) {
	states, err := loadStates(ctx, tx, universeID, m)
	if err != nil {
		return false, err
	}
	progress, next, evs := Check(rules, st, at, states)
	for _, p := range progress {
		if err := saveProgress(ctx, tx, universeID, m, p, next[p.Win], st.Wealth()); err != nil {
			return false, err
		}
	}
	for _, ev := range evs {
		text := Bulletin(ev, m.handle)
		if err := bulletin(ctx, tx, universeID, m.id, ev.Target.Win, ev.Kind, text); err != nil {
			return false, err
		}
		if ev.Kind == Won {
			rival := ""
			if m.rival {
				rival = m.handle
			}
			return true, end(ctx, tx, universeID, m.id, rival, ev.Target.Win, "won", 1, text)
		}
	}
	return false, nil
}
