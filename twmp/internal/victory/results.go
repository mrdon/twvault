package victory

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/twmp/internal/users"
)

// Told is a bulletin as stored: a line everyone in the game was told.
type Told struct {
	Kind string
	Text string
	At   time.Time
}

// Bulletins are the game's latest bulletins, newest first.
func Bulletins(ctx context.Context, db users.DB, universeID string, limit int) ([]Told, error) {
	rows, err := db.Query(ctx, `SELECT kind, text, created_at FROM game_bulletins
		WHERE universe_id = $1 ORDER BY created_at DESC, id DESC LIMIT $2`, universeID, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Told])
}

// Result is how a game ended, or was decided and played on.
type Result struct {
	Winner string // the winner's handle, "" if nobody
	Win    string // Win
	How    string // "won", or "end_date"
	Text   string
	At     time.Time
	// WinnerID is the winning member's user ID; RivalWon says a rival
	// won (Winner is its name).
	WinnerID string
	RivalWon bool
	// Choice is the owner's: Keep, End, or "" while undecided (Awaiting)
	// or for a game decided before choices (Ended then).
	Choice string
	Ended  bool
	// Day is the game's day at the result, 0 for one from before.
	Day int
}

// Awaiting says the result waits for the owner's choice.
func (r *Result) Awaiting() bool { return r != nil && r.Choice == "" && !r.Ended }

// Kept says the owner chose to play on.
func (r *Result) Kept() bool { return r != nil && r.Choice == Keep && !r.Ended }

// GameResult is the game's result; nil while it is still on.
func GameResult(ctx context.Context, db users.DB, universeID string) (*Result, error) {
	var r Result
	err := db.QueryRow(ctx, `SELECT coalesce(nullif(u.handle, ''), nullif(u.display_name, ''), g.winner_rival, ''),
			g.win, g.how, g.text, g.decided_at, coalesce(g.winner_id::text, ''), g.winner_rival IS NOT NULL,
			coalesce(g.choice, ''), x.ended_at IS NOT NULL, coalesce(g.day, 0)
		FROM game_results g JOIN universes x ON x.id = g.universe_id
		LEFT JOIN users u ON u.id = g.winner_id
		WHERE g.universe_id = $1`, universeID).
		Scan(&r.Winner, &r.Win, &r.How, &r.Text, &r.At, &r.WinnerID, &r.RivalWon, &r.Choice, &r.Ended, &r.Day)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &r, err
}

// Summary is the game page's section: the day it is, what wins, and
// how it ended.
type Summary struct {
	// Day is "Day 11 of 30", counting days played (DaysUp).
	Day    string
	Over   bool
	Wins   []string // "Most money: 2,000,000 credits"
	Result *Result
}

// SummaryOf is the section for a game with rules r (nil: a game without
// wins, which has none) on its day number day, and whether it is over.
func SummaryOf(ctx context.Context, db users.DB, universeID string, r *Rules, day int, over bool) *Summary {
	if r == nil {
		return nil
	}
	s := &Summary{Day: r.DayText(day), Over: over}
	for _, t := range r.Targets {
		s.Wins = append(s.Wins, t.Win.Label()+": "+Describe(t))
	}
	res, err := GameResult(ctx, db, universeID)
	if err != nil {
		log.Error("twmp: game result", "universe", universeID, "err", err)
	}
	s.Result = res
	return s
}
