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
// by now (DaysUp) and has none yet:
// whoever is furthest toward any win that is on finishes ahead, the
// most money breaking a tie. A game someone is playing waits for the
// turn to end, so its last check counts. It returns the games settled.
func (r *Referee) Settle(ctx context.Context, now time.Time) (int, error) {
	rows, err := r.Pool.Query(ctx, `SELECT id::text FROM universes u
		WHERE victory IS NOT NULL AND ended_at IS NULL AND `+DaysUp("u", "$1::timestamptz")+`
		AND NOT EXISTS (SELECT 1 FROM game_results g WHERE g.universe_id = u.id)
		AND NOT EXISTS (SELECT 1 FROM universe_turns t WHERE t.universe_id = u.id AND t.expires_at > now())`, now)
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
	// Each member's best share at the last census that measured them,
	// and their wealth then, in the order members joined, so a dead heat
	// goes the same way every time.
	rows, err := tx.Query(ctx, `SELECT DISTINCT ON (m.joined_at, m.user_id) m.user_id::text, p.win, p.share,
			(SELECT q.wealth FROM victory_progress q WHERE q.universe_id = p.universe_id AND q.user_id = p.user_id
				ORDER BY q.updated_at DESC LIMIT 1)
		FROM universe_members m
		JOIN victory_progress p ON p.universe_id = m.universe_id AND p.user_id = m.user_id
		WHERE m.universe_id = $1 AND p.win = ANY($2)
		ORDER BY m.joined_at, m.user_id, p.share DESC, p.win`, universeID, onWins(rules))
	if err != nil {
		return false, err
	}
	var scores []Score
	var sc Score
	var win string
	_, err = pgx.ForEachRow(rows, []any{&sc.UserID, &win, &sc.Best.Share, &sc.Wealth}, func() error {
		sc.Best.Win = Win(win)
		scores = append(scores, sc)
		return nil
	})
	if err != nil {
		return false, err
	}
	// The rivals race too, after the members, by slot: a dead heat goes
	// to the player.
	rows, err = tx.Query(ctx, `SELECT DISTINCT ON (r.slot) r.name, p.win, p.share,
			(SELECT q.wealth FROM rival_victory_progress q WHERE q.universe_id = p.universe_id AND q.slot = p.slot
				ORDER BY q.updated_at DESC LIMIT 1)
		FROM universe_rivals r
		JOIN rival_victory_progress p ON p.universe_id = r.universe_id AND p.slot = r.slot
		WHERE r.universe_id = $1 AND p.win = ANY($2)
		ORDER BY r.slot, p.share DESC, p.win`, universeID, onWins(rules))
	if err != nil {
		return false, err
	}
	sc = Score{}
	_, err = pgx.ForEachRow(rows, []any{&sc.Rival, &win, &sc.Best.Share, &sc.Wealth}, func() error {
		sc.Best.Win = Win(win)
		scores = append(scores, sc)
		return nil
	})
	if err != nil {
		return false, err
	}
	lead, ok := Leader(scores)
	text := NoWinner
	if ok {
		who := lead.Rival
		if who == "" {
			if who, err = handle(ctx, tx, universeID, lead.UserID); err != nil {
				return false, err
			}
		}
		text = Settled(who, lead.Best)
	}
	if err := bulletin(ctx, tx, universeID, lead.UserID, lead.Best.Win, "settled", text); err != nil {
		return false, err
	}
	brief, err := loadBrief(ctx, tx, universeID)
	if err != nil {
		return false, err
	}
	res := result{how: "end_date", winnerID: lead.UserID, rival: lead.Rival, win: lead.Best.Win, share: lead.Best.Share}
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
