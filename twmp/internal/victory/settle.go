package victory

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mrdon/twvault/internal/log"
)

// StartSettling settles games that have played their length, now and then
// every interval, until ctx ends.
func (r *Referee) StartSettling(ctx context.Context, every time.Duration) {
	go func() {
		t := time.NewTicker(every)
		defer t.Stop()
		for {
			if n, err := r.Settle(ctx, time.Now()); err != nil && ctx.Err() == nil {
				log.Error("twmp: settling ended games", "err", err)
			} else if n > 0 {
				log.Info("twmp: games settled", "count", n)
			}
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	}()
}

// Settle records the result of every game that has played its length
// by now (DaysUp) and has none yet: the Time win, the highest score
// (time.go). A game someone is playing waits for the turn to end, so
// its last check counts. It returns the games settled.
func (r *Referee) Settle(ctx context.Context, now time.Time) (int, error) {
	return r.settleDue(ctx, "", now)
}

// SettleGame is Settle for one game, as its day advances (turns) or
// someone opens it: the winner is known then, not when the next sweep
// comes round.
func (r *Referee) SettleGame(ctx context.Context, universeID string, now time.Time) error {
	_, err := r.settleDue(ctx, universeID, now)
	return err
}

// settleDue settles the games due by now, or only universeID if set.
func (r *Referee) settleDue(ctx context.Context, universeID string, now time.Time) (int, error) {
	rows, err := r.Pool.Query(ctx, `SELECT id::text FROM universes u
		WHERE ($2 = '' OR id::text = $2) AND victory IS NOT NULL AND ended_at IS NULL AND `+DaysUp("u", "$1::timestamptz")+`
		AND NOT EXISTS (SELECT 1 FROM game_results g WHERE g.universe_id = u.id)
		AND NOT EXISTS (SELECT 1 FROM universe_turns t WHERE t.universe_id = u.id AND t.expires_at > now())`, now, universeID)
	if err != nil {
		return 0, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return 0, err
	}
	n := 0
	for _, id := range ids {
		done, err := r.settle(ctx, id, now)
		if err != nil {
			return n, err
		}
		if done {
			n++
		}
	}
	return n, nil
}

func (r *Referee) settle(ctx context.Context, universeID string, now time.Time) (bool, error) {
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	var rules Rules
	err = tx.QueryRow(ctx, `SELECT victory FROM universes u WHERE id = $1 AND ended_at IS NULL
		AND NOT EXISTS (SELECT 1 FROM game_results g WHERE g.universe_id = u.id)
		FOR UPDATE SKIP LOCKED`, universeID).Scan(&rules)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil // settled, won or being judged meanwhile
	}
	if err != nil {
		return false, err
	}
	// The Time win: the highest score at the last census, which the
	// referee keeps with its brief; the richer in a tie.
	brief, err := loadBrief(ctx, tx, universeID)
	if err != nil {
		return false, err
	}
	lead, score, ok := timeLeader(brief)
	text := NoWinner
	res := result{how: "end_date", win: Time}
	if ok {
		text = TimeWon(lead.Name, score)
		res = result{how: "won", win: Time, share: 1}
		if lead.Rival {
			res.rival = lead.Name
		} else {
			res.winnerID = lead.UserID
		}
	}
	if err := bulletin(ctx, tx, universeID, res.winnerID, Time, "settled", text); err != nil {
		return false, err
	}
	if err := record(ctx, tx, universeID, rules, res, text, brief); err != nil {
		return false, err
	}
	return true, tx.Commit(ctx)
}

// onWins are the wins that are on, as stored.
func onWins(r Rules) []string {
	var out []string
	for _, t := range r.Targets {
		out = append(out, string(t.Win))
	}
	return out
}
