package victory

import (
	"context"
	"strconv"

	"github.com/jackc/pgx/v5"
)

// The Time win (docs/victories.md, "Time"): with it on, the game lasts
// its length in days played, and when the last day ends the highest
// score wins (score.go), the richer in a tie. With it off the game has
// no end date. The Daily Log counts the last days down.

// remainAt are the days left (today counted) the Daily Log announces.
var remainAt = []int{5, 1}

// DaysLeftKind is the Daily Log's countdown bulletin.
const DaysLeftKind = "days_left"

// Remaining is the line the Daily Log tells when n days remain, today
// counted.
func Remaining(n int) string {
	if n == 1 {
		return "The last day begins."
	}
	return strconv.Itoa(n) + " days remain."
}

// daysLeft tells everyone of the days left, at the census that first
// sees a day in remainAt: today counts once a call on it is saved, so
// the census after it knows the day. A game shorter than a count skips
// it (a 5-day game isn't told on its first day).
func daysLeft(ctx context.Context, tx pgx.Tx, universeID string, r Rules) error {
	var played int
	if err := tx.QueryRow(ctx, `SELECT days_played FROM universes WHERE id = $1`, universeID).Scan(&played); err != nil {
		return err
	}
	n := r.Days - played + 1
	if played <= 0 || n >= r.Days {
		return nil
	}
	for _, at := range remainAt {
		if n != at {
			continue
		}
		text := Remaining(n)
		var told bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM game_bulletins
			WHERE universe_id = $1 AND kind = $2 AND text = $3)`, universeID, DaysLeftKind, text).Scan(&told); err != nil {
			return err
		}
		if !told {
			return bulletin(ctx, tx, universeID, "", Time, DaysLeftKind, text)
		}
	}
	return nil
}

// TimeWon is the Daily Log's line when who wins by Time with score.
func TimeWon(who string, score int64) string {
	return who + " wins by Time: the highest score, " + Comma(score) + "."
}

// timeScore is a trader's score in a brief; one from before scores were
// kept is counted from what it holds (no citadels or kills).
func timeScore(b briefTrader) int64 {
	if b.Score != nil {
		return *b.Score
	}
	return ScoreOf(ScoreInput{Experience: b.Experience, Worth: b.Credits + b.Bank + b.Treasuries,
		Planets: int64(b.Planets), Sectors: int64(b.Sectors)}).Total
}

// timeLeader is who wins by Time among the last census's traders: the
// highest score, then the richer, then a player over a rival, then the
// first in the brief. ok is false when nobody scored or has anything.
func timeLeader(brief []briefTrader) (briefTrader, int64, bool) {
	var best briefTrader
	var bestScore, bestWealth int64
	ok := false
	for _, b := range brief {
		s, w := timeScore(b), b.Credits+b.Bank+b.Treasuries
		if s <= 0 && w <= 0 {
			continue
		}
		if !ok || s > bestScore || s == bestScore && (w > bestWealth || w == bestWealth && best.Rival && !b.Rival) {
			best, bestScore, bestWealth, ok = b, s, w, true
		}
	}
	return best, bestScore, ok
}
