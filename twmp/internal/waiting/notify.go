package waiting

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/twmp/internal/mail"
	"github.com/mrdon/twvault/twmp/internal/users"
	"github.com/mrdon/twvault/twmp/internal/victory"
)

// A game is free when nobody holds its turn lease: no row in
// universe_turns, or only one past its expiry. Computer rivals play
// while the lease is still held, after the player's call, so a game is
// busy until they're done too: nobody could call in before then anyway.
//
// Nothing here runs while nobody plays: no timer, no sweep. The emails
// go out from a hang-up (turns' Freed hook), at once: Free drops the
// caller's own ask, then Send emails everyone else waiting if the game
// is still free. It's opt-in and one-shot, so a caller who hangs up and
// calls straight back costs each waiter at most one email. A lease left
// to expire (the server died mid-call) emails nobody until the next
// call ends; the asks stay in the database for it. Each email's row is
// deleted in the statement that picks it, so two servers never send it
// twice.

// Notifier emails the players waiting for a game once it is free.
type Notifier struct {
	DB      users.DB
	Mail    mail.Sender
	BaseURL string // the site's public URL, for the link
}

// Freed is the turns hook: callerID's call on the game has ended. It
// returns at once and logs its own failures.
func (n *Notifier) Freed(universeID, callerID string) {
	go func() {
		ctx := context.Background()
		err := n.Free(ctx, universeID, callerID)
		if err == nil {
			err = n.Send(ctx, universeID)
		}
		if err != nil {
			log.Error("twmp: emailing players waiting for a game", "universe", universeID, "err", err)
		}
	}()
}

// Free drops callerID's own ask, if they made one before they got on:
// they have just been on and need no email about it.
func (n *Notifier) Free(ctx context.Context, universeID, callerID string) error {
	_, err := n.DB.Exec(ctx, `DELETE FROM universe_waiters WHERE universe_id = $1 AND user_id::text = $2`,
		universeID, callerID)
	return err
}

// Send emails everyone waiting for the game, once, if it is free now,
// and takes them off its list. Asks that no longer stand are dropped
// unsent: the player left the game (or was removed, or disabled), or
// the game is over. If someone is on, nothing happens: their hang-up
// will try again.
func (n *Notifier) Send(ctx context.Context, universeID string) error {
	rows, err := n.DB.Query(ctx, `WITH w AS (
			DELETE FROM universe_waiters w
			WHERE w.universe_id = $1
			  AND NOT EXISTS (SELECT 1 FROM universe_turns t WHERE t.universe_id = w.universe_id AND t.expires_at > now())
			RETURNING w.universe_id, w.user_id)
		SELECT e.email, g.name
		FROM w JOIN universes g ON g.id = w.universe_id
		JOIN users p ON p.id = w.user_id AND p.disabled_at IS NULL
		JOIN universe_members m ON m.universe_id = w.universe_id AND m.user_id = w.user_id
		JOIN LATERAL (SELECT email FROM user_emails e WHERE e.user_id = w.user_id
			ORDER BY e.verified_at IS NULL, e.created_at LIMIT 1) e ON true
		WHERE g.ended_at IS NULL AND NOT `+victory.DaysUp("g", "now()"), universeID)
	if err != nil {
		return err
	}
	type note struct{ to, game string }
	notes, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (note, error) {
		var x note
		return x, r.Scan(&x.to, &x.game)
	})
	if err != nil {
		return err
	}
	page := n.BaseURL + "/games/" + universeID
	var errs []error
	for _, x := range notes {
		// The row is gone already: a failed send isn't retried, so a
		// broken relay can't mail anyone twice.
		msg := mail.Message{To: x.to, Subject: x.game + " is free on TW Kelvin", Body: freeBody(x.game, page+"/play", page)}
		if err := n.Mail.Send(ctx, msg); err != nil {
			errs = append(errs, err) // the others are still sent
		}
	}
	return errors.Join(errs...)
}

func freeBody(game, play, page string) string {
	return fmt.Sprintf(`%s is free on TW Kelvin. Play:

%s

You're getting this because you asked TW Kelvin to email you when %s
was free. This is the only email about it: if someone else gets on
first, you can ask again on the game's page:

%s

-- The Sysop
`, game, play, game, page)
}
