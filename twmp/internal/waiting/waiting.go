// Package waiting is for players who find someone else on a game: who
// is on and since when (the turn lease), and a one-time email once the
// call ends, for those who ask for it. Players in a game see each
// other's handles already, so naming who is on shows nothing new.
package waiting

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mrdon/twvault/twmp/internal/mail"
	"github.com/mrdon/twvault/twmp/internal/users"
)

// OnNow is the player on a game's line.
type OnNow struct {
	UserID string
	Handle string
	Since  time.Time
}

// Current returns who is on the game now, nil if nobody is. A lease
// past its expiry (its holder crashed) counts as free, as turns does.
func Current(ctx context.Context, db users.DB, universeID string) (*OnNow, error) {
	var o OnNow
	err := db.QueryRow(ctx, `SELECT t.user_id::text,
			coalesce(nullif(h.handle, ''), nullif(h.display_name, ''), 'A player'), t.taken_at
		FROM universe_turns t JOIN users h ON h.id = t.user_id
		WHERE t.universe_id = $1 AND t.expires_at > now()`, universeID).Scan(&o.UserID, &o.Handle, &o.Since)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &o, nil
}

// Ask has userID emailed once when the current call on the game ends.
// Asking twice is harmless.
func Ask(ctx context.Context, db users.DB, universeID, userID string) error {
	_, err := db.Exec(ctx, `INSERT INTO universe_waiters (universe_id, user_id) VALUES ($1, $2)
		ON CONFLICT DO NOTHING`, universeID, userID)
	return err
}

// Asked reports whether userID is waiting for an email about the game.
func Asked(ctx context.Context, db users.DB, universeID, userID string) (bool, error) {
	var ok bool
	err := db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM universe_waiters
		WHERE universe_id = $1 AND user_id = $2)`, universeID, userID).Scan(&ok)
	return ok, err
}

// Notifier emails the players waiting for a game when a call on it ends.
type Notifier struct {
	DB      users.DB
	Mail    mail.Sender
	BaseURL string // the site's public URL, for the link
}

// Free is told that callerID's call on the game has ended. Everyone
// waiting is emailed once and taken off the list; the caller, if they
// had asked, has been on since and needs no email.
func (n *Notifier) Free(ctx context.Context, universeID, callerID string) error {
	rows, err := n.DB.Query(ctx, `WITH w AS (
			DELETE FROM universe_waiters WHERE universe_id = $1 RETURNING user_id)
		SELECT e.email, g.name, coalesce((SELECT nullif(c.handle, '') FROM users c WHERE c.id::text = $2), 'The last player')
		FROM w JOIN users p ON p.id = w.user_id AND p.disabled_at IS NULL
		JOIN universes g ON g.id = $1
		JOIN universe_members m ON m.universe_id = g.id AND m.user_id = w.user_id
		JOIN LATERAL (SELECT email FROM user_emails e WHERE e.user_id = p.id
			ORDER BY e.verified_at IS NULL, e.created_at LIMIT 1) e ON true
		WHERE w.user_id::text <> $2`, universeID, callerID)
	if err != nil {
		return err
	}
	type note struct{ to, game, caller string }
	notes, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (note, error) {
		var x note
		return x, r.Scan(&x.to, &x.game, &x.caller)
	})
	if err != nil {
		return err
	}
	link := n.BaseURL + "/games/" + universeID + "/play"
	var errs []error
	for _, x := range notes {
		msg := mail.Message{To: x.to, Subject: x.game + " is free", Body: freeBody(x.game, x.caller, link)}
		if err := n.Mail.Send(ctx, msg); err != nil {
			errs = append(errs, err) // the others are still sent
		}
	}
	return errors.Join(errs...)
}

func freeBody(game, caller, link string) string {
	return fmt.Sprintf(`%s has hung up, so %s is free.

Call now:

%s

You asked to hear when it was free; this is the only email about it. If
someone else calls first, you can ask again.

-- The Sysop
`, caller, game, link)
}
