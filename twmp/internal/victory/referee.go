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
// ended nothing more (its history still grows). A game with a result
// (won or settled, waiting for its owner's choice or played on) is
// still measured, so its standings and warnings stay current, but no
// further win is awarded: a later win is told once as a bulletin
// (AlsoWon).
func (r *Referee) Counted(ctx context.Context, c Count) error {
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	// The universe's row serialises the referee's work on one game with
	// the end date's settling and the owner's choice.
	var rules *Rules
	var ended *time.Time
	var key string
	var decided bool
	var offset int
	err = tx.QueryRow(ctx, `SELECT victory, ended_at, coalesce(latest_blob, initial_blob, ''),
			EXISTS (SELECT 1 FROM game_results g WHERE g.universe_id = u.id), day_offset
		FROM universes u WHERE id = $1 FOR UPDATE`, c.UniverseID).Scan(&rules, &ended, &key, &decided, &offset)
	if err != nil || rules == nil || c.Census == nil {
		return err
	}
	// Holds count the game's days, not the host's: a fast forward moves
	// the game's calendar (the offset its save recorded) a day on.
	gameAt := c.At.AddDate(0, 0, offset)
	// The judgement runs once the save it looked at is the game's latest
	// (turns.Referee), so that is the save the census belongs to.
	hist := keep(ctx, tx, c, saves.Seq(key), rules)
	if ended != nil {
		return tx.Commit(ctx)
	}
	savepoint(ctx, tx, "score publishing", c.UniverseID, func(db pgx.Tx) error {
		return publishScores(ctx, db, c.UniverseID)
	})
	if rules.Timed() && !decided {
		if err := daysLeft(ctx, tx, c.UniverseID, *rules); err != nil {
			return err
		}
	}
	ms, err := members(ctx, tx, c.UniverseID, c.UserID)
	if err != nil {
		return err
	}
	brief := briefOf(c.Census, ms, *rules, hist)
	if err := saveBrief(ctx, tx, c.UniverseID, brief); err != nil {
		return err
	}
	// After a win the rest are still measured, so the result tells of
	// everyone as they stand.
	var res *result
	var text string
	for _, m := range ms {
		p, ok := c.Census.Player(m.handle)
		if !ok {
			continue // no trader yet, or deleted by the game
		}
		won, err := judge(ctx, tx, c.UniverseID, m, *rules, StandingOf(c.Census, p), gameAt, decided)
		if err != nil {
			return err
		}
		if won != nil {
			res = &result{how: "won", winnerID: m.id, win: won.Target.Win, share: 1}
			if m.rival {
				res.winnerID, res.rival = "", m.handle
			}
			text, decided = Bulletin(*won, m.handle), true
		}
	}
	if res != nil {
		if err := record(ctx, tx, c.UniverseID, *rules, *res, text, brief); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// keep records census c in the history, returning its traders as
// recorded (scored); failing loses only the history row (and the
// scores), never the judgement.
func keep(ctx context.Context, tx pgx.Tx, c Count, seq int, r *Rules) []histTrader {
	var out []histTrader
	savepoint(ctx, tx, "census history", c.UniverseID, func(db pgx.Tx) error {
		var err error
		out, err = recordHistory(ctx, db, c.UniverseID, seq, c.Census, c.Records, r, false)
		return err
	})
	return out
}

// savepoint runs f in a savepoint of tx: failing loses only what f did,
// logged as what.
func savepoint(ctx context.Context, tx pgx.Tx, what, universeID string, f func(pgx.Tx) error) {
	sp, err := tx.Begin(ctx)
	if err == nil {
		err = f(sp)
		if err == nil {
			err = sp.Commit(ctx)
		} else {
			sp.Rollback(ctx)
		}
	}
	if err != nil {
		log.Error("twmp: "+what, "universe", universeID, "err", err)
	}
}

// judge checks one member's standing; it returns their win, if this
// census awards one (never once the game is decided).
func judge(ctx context.Context, tx pgx.Tx, universeID string, m member, rules Rules,
	st Standing, at time.Time, decided bool) (*Event, error) {
	states, err := loadStates(ctx, tx, universeID, m)
	if err != nil {
		return nil, err
	}
	progress, next, evs := Check(rules, st, at, states)
	var told []Event
	for _, ev := range evs {
		if ev.Kind == Won {
			if states[ev.Target.Win].Won {
				continue // told already
			}
			s := next[ev.Target.Win]
			s.Won = true
			next[ev.Target.Win] = s
		}
		told = append(told, ev)
	}
	for _, p := range progress {
		if err := saveProgress(ctx, tx, universeID, m, p, next[p.Win], st.Wealth()); err != nil {
			return nil, err
		}
	}
	for _, ev := range told {
		kind, text := ev.Kind, Bulletin(ev, m.handle)
		if ev.Kind == Won && decided {
			kind, text = AlsoWonKind, AlsoWon(ev.Target, m.handle)
		}
		if err := bulletin(ctx, tx, universeID, m.id, ev.Target.Win, kind, text); err != nil {
			return nil, err
		}
		if ev.Kind == Won && !decided {
			return &ev, nil
		}
	}
	return nil, nil
}
