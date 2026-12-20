// Package rivalplay plays a game's computer rivals (package rivals) in a
// live TW Kelvin game: turns calls it for a short slice before a
// player's first call of a game day, and for the rest of the rivals'
// day right after a player's turn is saved, while the game is still
// held (docs/server.md, "Rivals"). It never runs on its own, so a game
// nobody plays costs nothing.
//
// In the short slice every rival in turn plays at most the server's
// turns before a call, all of them within its time; those that don't
// fit go first next time. Rivals get turns as players do: in a classic
// game what the game's day gave them; in a rolling game a grant by the
// players' own rule (turns.RollingGrant), banked up to the game's days.
package rivalplay

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mrdon/twvault/internal/game"
	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/internal/tw103d/rolling"
	"github.com/mrdon/twvault/twmp/internal/play"
	"github.com/mrdon/twvault/twmp/internal/rivals"
	"github.com/mrdon/twvault/twmp/internal/sitecfg"
	"github.com/mrdon/twvault/twmp/internal/turns"
	"github.com/mrdon/twvault/twmp/internal/universes"
	"github.com/mrdon/twvault/twmp/internal/victory"
)

// Hook is turns' Rivals hook.
type Hook struct {
	Pool     *pgxpool.Pool
	Settings *sitecfg.Store
}

var _ turns.Rivals = (*Hook)(nil)

// restWall is each rival's limit on the rest of its day, after a turn
// or before a fast forward (turns.Service.FastForward): a backstop, as
// a day of turns takes a rival about a minute. Nobody waits on the
// page for it, so every
// rival plays its whole day, one after another; one that hits the
// limit hangs up, keeps what it did, and the next plays.
var restWall = 5 * time.Minute

// playDay plays one rival's day; a variable so a test can make one fail.
var playDay = rivals.PlayDay

// gameInfo is what a slice needs to know of the game.
type gameInfo struct {
	seed   uint64
	cursor int
	mode   universes.TurnMode
	wins   gameWins
	now    time.Time // the database's clock, which grants count by
	rivals []universes.Rival
	cloaks bool // the rivals may sleep cloaked (universes.Spec.RivalCloaks)
}

// Due says whether the game has rivals to play: some, and a turns per
// play above 0. See turns.Rivals.
func (h *Hook) Due(ctx context.Context, universeID string) (bool, error) {
	limit, err := h.Settings.Int(ctx, sitecfg.RivalTurns)
	if err != nil || limit <= 0 {
		return false, err
	}
	var n int
	err = h.Pool.QueryRow(ctx, `SELECT count(*) FROM universe_rivals WHERE universe_id = $1`, universeID).Scan(&n)
	return n > 0, err
}

// Play plays the slice. See turns.Rivals.
func (h *Hook) Play(ctx context.Context, s turns.RivalSlice) (turns.RivalSave, error) {
	limit, err := h.Settings.Int(ctx, sitecfg.RivalTurns)
	if err != nil || limit <= 0 {
		return nil, err
	}
	secs, err := h.Settings.Int(ctx, sitecfg.RivalSliceSeconds)
	if err != nil {
		return nil, err
	}
	budget := time.Duration(secs) * time.Second
	report := s.Report
	if report == nil {
		report = func(play.ForwardStep) {}
	}
	g, err := load(ctx, h.Pool, s.UniverseID)
	if err != nil || len(g.rivals) == 0 {
		return nil, err
	}
	whole := !s.Before
	if whole {
		// The rest of the day the rivals are owed, after a turn or
		// before a fast forward: the game's own turns per day (or a
		// rolling grant's day) are the only limit, and each rival has
		// its own time (restWall), not a share of a slice's. Only the
		// short slice before a player's call keeps the per-play limits,
		// as the player waits on it.
		limit, budget = rolling.MaxTurns, time.Duration(len(g.rivals))*(restWall+time.Minute)
	}
	date := game.GameNow(s.GameDir)
	wins := g.wins.on(date)
	ran := map[int]time.Time{} // rolling clocks to save, by slot
	var played []int           // slots that played their day
	start := time.Now()
	slots := failedLast(order(len(g.rivals), g.cursor), g.rivals)
	owedBy := map[int]int{} // by slot, for the report
	if s.Report != nil {
		owed, err := plan(s.GameDir, slots, g, limit, s.Ahead)
		if err != nil {
			return nil, err
		}
		for i, slot := range slots {
			owedBy[slot] = owed[i].Owed
		}
		report(play.ForwardStep{Kind: play.StepRivals, Rivals: owed})
	}
	errs := map[int]string{} // by slot: rivals whose day failed
	gone, err := runSlice(ctx, slots, budget,
		func() time.Duration { return time.Since(start) },
		isolate(ctx, errs, func(ctx context.Context, slot int, wall time.Duration) error {
			r := g.rivals[slot]
			if benched(r, g.now) {
				report(play.ForwardStep{Kind: play.StepRival, Rival: r.Name, Done: true, Stopped: "sits out after an error"})
				return nil
			}
			if whole {
				wall = min(wall, restWall)
			}
			// Destroyed earlier today: the game would only say so and
			// exit. It sits out quietly, its turns as they were.
			if days, err := waitDays(s.GameDir, r.Name); err != nil || days > 0 {
				if err != nil {
					return rivalFailed(r.Name, err)
				}
				log.Info("twmp: rival locked out", "universe", s.UniverseID, "rival", r.Name, "days", days)
				report(play.ForwardStep{Kind: play.StepRival, Rival: r.Name, Done: true, Stopped: lockedOut(days)})
				played = append(played, slot)
				return nil
			}
			if g.mode.Rolling() {
				if s.Ahead > 0 {
					// A fast forward's day, as if it had just passed: rivals
					// bank nothing, so time they waited before it stays lost.
					last := g.now.Add(-s.Ahead)
					r.LastRunAt = &last
				}
				at, ok, err := grantRival(s.GameDir, r, g)
				if err != nil {
					report(play.ForwardStep{Kind: play.StepRival, Rival: r.Name, Done: true, Err: err.Error()})
					return rivalFailed(r.Name, err)
				}
				if !ok {
					report(play.ForwardStep{Kind: play.StepRival, Rival: r.Name, Done: true, Stopped: "nothing to play"})
					return nil
				}
				ran[slot] = at
			}
			owed := owedBy[slot]
			report(play.ForwardStep{Kind: play.StepRival, Rival: r.Name, Owed: owed})
			began := time.Now()
			var last time.Time
			turns := func(used int) {
				// A day can run hundreds of turns: the page needs no more
				// than a step a second.
				if time.Since(last) >= time.Second {
					last = time.Now()
					report(play.ForwardStep{Kind: play.StepRival, Rival: r.Name, Owed: owed, Used: used})
				}
			}
			rep, err := playDay(ctx, rivals.Day{Version: s.Version, GameDir: s.GameDir, Name: r.Name, Ship: r.Name,
				Persona: r.Persona(), Seed: g.seed, Date: date, MaxTurns: limit, MaxBusy: s.MaxBusy, Wall: wall,
				Wins: wins, Cloaks: g.cloaks, Turns: turns, Logf: func(f string, a ...any) { log.Debug("twmp: rival " + fmt.Sprintf(f, a...)) }})
			log.Info("twmp: rival played", "universe", s.UniverseID, "rival", r.Name, "turns", rep.TurnsUsed,
				"stopped", rep.Stopped, "took", rep.Wall, "err", err,
				"failures", rep.Failures, "last_failure", rep.LastFailure)
			done := play.ForwardStep{Kind: play.StepRival, Rival: r.Name, Owed: owed, Used: rep.TurnsUsed,
				Done: true, Stopped: rep.Stopped}
			if err != nil && (errors.Is(err, context.DeadlineExceeded) || time.Since(began) >= wall) {
				played = append(played, slot)
				done.Stopped = "out of time"
				report(done)
				if whole {
					// Its own limit, not the others': they still play.
					return nil
				}
				return errOutOfTime
			}
			if err != nil {
				done.Err = err.Error()
				report(done)
				return rivalFailed(r.Name, err)
			}
			report(done)
			played = append(played, slot)
			return nil
		}))
	if err != nil {
		// Only the slice itself failing (the server shutting down; one
		// rival's failure is isolate's): the game's files go, but the
		// failure is kept and the rival plays last (failedLast).
		return failed(s.UniverseID, slots[gone], len(g.rivals), err), err
	}
	log.Info("twmp: rivals' slice", "universe", s.UniverseID, "played", len(played), "of", len(slots),
		"failed", len(errs), "took", time.Since(start))
	if len(played) == 0 && len(errs) == 0 {
		return nil, nil
	}
	next := nextCursor(g.cursor, len(g.rivals), gone)
	return func(ctx context.Context, tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE universes SET rival_cursor = $2 WHERE id = $1`,
			s.UniverseID, next); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE universe_rivals SET last_error = NULL, last_error_at = NULL
			WHERE universe_id = $1 AND slot = ANY($2)`, s.UniverseID, played); err != nil {
			return err
		}
		for slot, msg := range errs {
			if _, err := tx.Exec(ctx, `UPDATE universe_rivals SET last_error = $3, last_error_at = now()
				WHERE universe_id = $1 AND slot = $2`, s.UniverseID, slot, msg); err != nil {
				return err
			}
		}
		for slot, at := range ran {
			if _, err := tx.Exec(ctx, `UPDATE universe_rivals SET last_run_at = $3
				WHERE universe_id = $1 AND slot = $2`, s.UniverseID, slot, at); err != nil {
				return err
			}
		}
		return nil
	}, nil
}

// failed records a failed slice: the error on the rival's row, and the
// order turned so that it comes last (rivals.Order starts at the
// cursor, so the slot before the cursor is last).
func failed(universeID string, slot, n int, cause error) turns.RivalSave {
	return func(ctx context.Context, tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE universes SET rival_cursor = $2 WHERE id = $1`,
			universeID, (slot+1)%n); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE universe_rivals SET last_error = $3, last_error_at = now()
			WHERE universe_id = $1 AND slot = $2`, universeID, slot, cause.Error())
		return err
	}
}

// grantRival sets a rolling game's rival's turns for the slice, through
// the same edit of its own record as a player's grant. ok is false when
// it has nothing to play yet. A rival with no trader yet is left to the
// game, which gives a new trader a day; its clock starts now.
func grantRival(dir string, r universes.Rival, g gameInfo) (at time.Time, ok bool, err error) {
	at, ok = g.now, true
	found, err := rolling.Update(dir, r.Name, func(tr rolling.Trader) int {
		var n int
		n, at, ok = grant(tr, g.mode, r.LastRunAt, g.now)
		return n
	})
	if err != nil {
		return at, false, err
	}
	if !found {
		return g.now, true, nil
	}
	return at, ok, nil
}

// load reads the game's rivals and what they play by.
func load(ctx context.Context, db *pgxpool.Pool, id string) (gameInfo, error) {
	var g gameInfo
	var seed int64
	var rules *victory.Rules
	err := db.QueryRow(ctx, `SELECT rival_seed, rival_cursor, turn_mode, bank_days, grant_hours, victory,
			days_played, last_day, now(), rival_cloaks
		FROM universes WHERE id = $1`, id).Scan(&seed, &g.cursor, &g.mode.Mode, &g.mode.BankDays,
		&g.mode.GrantHours, &rules, &g.wins.played, &g.wins.last, &g.now, &g.cloaks)
	if err != nil {
		return g, err
	}
	g.seed = uint64(seed)
	g.wins.rules = rules
	g.rivals, err = universes.Rivals(ctx, db, id)
	return g, err
}

// gameWins is the game's rules with the days it has played
// (victory.DaysUp), for the rivals' Wins on a date.
type gameWins struct {
	rules  *victory.Rules
	played int
	last   *time.Time
}

// on is the game's targets as a rival knows them on the game's date:
// what the game's page shows every player, so a rival races for the
// wins that are on. Its day counts days played, so Began is as many
// days back as the game has played, not when it was made. A game
// without an end is on its last day from its length on, every day, so
// a rival plays to finish.
func (g gameWins) on(date time.Time) rivals.Wins {
	w := winsOf(g.rules)
	if g.rules == nil || g.rules.Days <= 0 {
		return w
	}
	day := victory.DayNumber(g.played, g.last, date)
	if g.rules.Endless {
		w.Days = max(w.Days, day)
	}
	w.Began = date.AddDate(0, 0, 1-day)
	return w
}

// winsOf is the targets of rules, without the game's days.
func winsOf(rules *victory.Rules) rivals.Wins {
	if rules == nil {
		return rivals.Wins{}
	}
	w := rivals.Wins{Days: rules.Days, Sectors: victory.Sectors, Score: rules.Timed()}
	if w.Score {
		w.AreaFighters = victory.ScoreFighters // a held sector, as the score counts it
	}
	for _, t := range rules.Targets {
		switch t.Win {
		case victory.Money:
			w.Money = t.Amount
		case victory.Experience:
			w.Experience = int(t.Amount)
		case victory.Bases:
			w.Bases, w.BaseLevel = int(t.Amount), t.Level
		case victory.Area:
			w.Area, w.AreaFighters = int(t.Amount), t.Fighters
		}
	}
	return w
}
