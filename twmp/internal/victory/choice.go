package victory

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mrdon/twvault/twmp/internal/audit"
)

// Keep playing or end the game, as Civilization V asks: a win (or the
// end date's settling) records the game's result and leaves the game
// waiting for its owner's choice.
//
//   - Undecided: nobody may call, the owner included (AwaitingSQL;
//     turns refuses with ErrAwaitingChoice). Letting calls go on would
//     have them played in a game that may then be ended, and the end
//     date's case is over by its date anyway; the owner decides with a
//     click on the game page.
//   - Keep playing: the result stays recorded and the game plays on,
//     past its end date too. The referee goes on measuring, warning
//     and telling of surges, but awards nothing: a later win is told
//     once as a bulletin (AlsoWon). There is no second settling.
//   - End the game: the game is over (ended_at); new turns get
//     ErrGameOver, as before choices existed. A game played on can
//     still be ended so later; nothing else changes a choice.
//
// Loading a save from before the result clears it and the choice
// (internal/saves keeps game_results whole).

// Choices.
const (
	Keep = "keep"
	End  = "end"
)

var (
	// ErrNoChoice: the game has no result waiting for a choice.
	ErrNoChoice = errors.New("this game has no result waiting for a choice")
	// ErrBadChoice: not Keep or End.
	ErrBadChoice = errors.New("choose to keep playing or end the game")
)

// Choose records the owner's choice for the game's result; the caller
// checks actorID owns the game. It is audited, and told in the game's
// Daily Log.
func Choose(ctx context.Context, pool *pgxpool.Pool, universeID, actorID, choice string) error {
	if choice != Keep && choice != End {
		return ErrBadChoice
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var win string
	err = tx.QueryRow(ctx, `SELECT g.win FROM universes u JOIN game_results g ON g.universe_id = u.id
		WHERE u.id = $1 AND u.ended_at IS NULL AND (g.choice IS NULL OR (g.choice = 'keep' AND $2 = 'end'))
		FOR UPDATE OF u, g`, universeID, choice).Scan(&win)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNoChoice
	}
	if err != nil {
		return err
	}
	// Ending a game played on keeps the keep: the result says play
	// went on past it.
	if _, err := tx.Exec(ctx, `UPDATE game_results SET choice = $2, chosen_by = $3, chosen_at = now()
		WHERE universe_id = $1 AND choice IS NULL`, universeID, choice, actorID); err != nil {
		return err
	}
	text := "The game's owner chose to play on. The result stands; no further win is awarded."
	if choice == End {
		text = "The game's owner ended the game."
		if _, err := tx.Exec(ctx, `UPDATE universes SET ended_at = now() WHERE id = $1`, universeID); err != nil {
			return err
		}
	}
	if err := bulletin(ctx, tx, universeID, actorID, Win(win), "choice", text); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, &actorID, audit.GameChoice, nil,
		map[string]any{"id": universeID, "choice": choice}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// AwaitingSQL says whether universe a's result waits for its owner's
// choice.
func AwaitingSQL(a string) string {
	return `(` + a + `.ended_at IS NULL AND EXISTS (SELECT 1 FROM game_results gr
		WHERE gr.universe_id = ` + a + `.id AND gr.choice IS NULL))`
}

// OverSQL says whether universe a is over at now (SQL): ended, waiting
// for its owner's choice, or past its length (DaysUp) unless its owner
// chose to play on.
func OverSQL(a, now string) string {
	return `(` + a + `.ended_at IS NOT NULL OR ` + AwaitingSQL(a) + ` OR (` + DaysUp(a, now) + `
		AND NOT EXISTS (SELECT 1 FROM game_results gk WHERE gk.universe_id = ` + a + `.id AND gk.choice = 'keep')))`
}
