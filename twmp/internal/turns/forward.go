package turns

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mrdon/twvault/internal/dos"
	"github.com/mrdon/twvault/internal/game"
	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/twmp/internal/audit"
	"github.com/mrdon/twvault/twmp/internal/play"
	"github.com/mrdon/twvault/twmp/internal/saves"
	"github.com/mrdon/twvault/twmp/internal/universes"
)

// Fast forward (docs/server.md, "Fast forward"). Once every member has
// played since the game's day began (universes.ForwardState), any of
// them may move the game on a day instead of waiting: what a server
// would have done had 24 hours passed, under the turn lease like a call.
//
//  1. The rivals play out the day they are owed: in a classic game the
//     rest of today, before the night throws their unused turns away;
//     in a rolling game a day's grant on top of what time already gave
//     them. Either way the players' whole day, not one slice of it.
//  2. The game's calendar moves on a day (its day offset, or a hot
//     seat game's pinned day with universes.game_day; the game and its
//     maintenance read the date through it, so recordings replay) and
//     that night's maintenance runs: EXTERN, then the add-ons.
//  3. A rolling game's players' grant clocks move back a day, so their
//     next call grants a day's turns, up to their bank.
//
// The next call finds a new day: a classic game refills its traders as
// on any new day.

// forwardBy is the one step a fast forward takes. Partial days would
// only let the rivals play part of theirs.
const forwardBy = 24 * time.Hour

// forwardWall is a backstop on a whole fast forward, once it holds the
// game: past it the work stops and nothing is saved. Each rival's day
// has its own, shorter, limit (rivalplay).
var forwardWall = 30 * time.Minute

// ErrNoForward: the game can't fast forward now (someone hasn't played
// today, or the game is over).
var ErrNoForward = errors.New("the game can fast forward once every player has played today")

// FastForward moves the game on a day for userID, a member, and saves
// it. ErrBusy if someone holds the game. report, if not nil, gets each
// step as it happens (play.Forwarder).
//
// It is all or nothing: the work happens in a working directory, and
// one transaction (saveForward) makes it the game's state. Anything
// that stops it before then (an error, the backstop, the process
// dying) leaves the game as it was, but for a failed rival's record;
// the turn is released, or expires.
func (s *Service) FastForward(ctx context.Context, universeID, userID string, report func(play.ForwardStep)) error {
	if report == nil {
		report = func(play.ForwardStep) {}
	}
	s.once.Do(s.defaults)
	// Shutdown waits for it, as for a live turn.
	s.mu.Lock()
	if s.closing {
		s.mu.Unlock()
		return ErrShuttingDown
	}
	s.wg.Add(1)
	s.mu.Unlock()
	defer s.wg.Done()
	u, err := lookup(ctx, s.Pool, universeID, userID)
	if err != nil {
		return err
	}
	v, err := universes.GameVersion(u.version)
	if err != nil {
		return err
	}
	// A call left behind (a crash, or a suspension its player didn't
	// come back to) is saved first, as OpenTurn does: taking its lease
	// over would drop it.
	s.Salvage(ctx, universeID)
	l, err := take(ctx, s.Pool, universeID, userID, s.LeaseTTL, s.Presence.ID())
	if err != nil {
		return err
	}
	// Once started it finishes, even if the player's browser gives up,
	// within the backstop.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), forwardWall)
	defer cancel()
	// The rivals' days can take longer than the lease: keep it held.
	stop := s.holdLease(ctx, l)
	defer stop()
	dir := filepath.Join(s.WorkDir, universeID, "forward-"+l.token)
	defer func() {
		if rerr := os.RemoveAll(dir); rerr != nil {
			log.Error("twmp: remove fast-forward dir", "dir", dir, "err", rerr)
		}
		_ = os.Remove(filepath.Dir(dir))
	}()
	gs := &game.Session{Version: v, GameDir: dir}
	err = s.forward(ctx, l, u.version, gs, userID, u.turns.Rolling(), report)
	// Released whatever happened; a no-op if the turn was lost.
	err = errors.Join(err, l.release(context.Background(), s.Pool))
	// The day that just ended may have been the last: the winner is
	// known before the fast forward counts as done.
	s.settleGame(universeID)
	if s.Freed != nil {
		s.Freed(universeID, userID)
	}
	return err
}

// holdLease refreshes l every third of the lease until stop is called.
func (s *Service) holdLease(ctx context.Context, l *lease) (stop func()) {
	done := make(chan struct{})
	go func() {
		t := time.NewTicker(s.LeaseTTL / 3)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-ctx.Done():
				return
			case <-t.C:
				if err := l.refresh(ctx, s.Pool, s.LeaseTTL); err != nil {
					log.Error("twmp: hold the game", "universe", l.universeID, "err", err)
				}
			}
		}
	}()
	return func() { close(done) }
}

func (s *Service) forward(ctx context.Context, l *lease, version string, gs *game.Session, userID string, rolling bool,
	report func(play.ForwardStep)) error {
	id := l.universeID
	key, err := s.blobKey(ctx, id)
	if err != nil {
		return err
	}
	if err := s.restore(ctx, key, gs.GameDir); err != nil {
		return err
	}
	s.upgradeFixes(ctx, id, gs.GameDir)
	if _, err := setCalendar(ctx, s, id, gs.GameDir); err != nil {
		return err
	}
	// Checked against the game's own date, under the lease: the page's
	// view may be stale, and midnight may have turned the day already.
	f, err := universes.ForwardState(ctx, s.Pool, id, game.GameNow(gs.GameDir))
	if err != nil {
		return err
	}
	if !f.Due() {
		return ErrNoForward
	}
	release, err := gs.Lock()
	if err != nil {
		return err
	}
	defer release()
	gs.Started = func(m *dos.Machine) { m.MaxBusy = s.MaxBusy }
	quiet := func(string) {}
	// The night before today's normally ran at the call that spent the
	// turns; this only covers a game restored from older state.
	if _, err := gs.CatchUp(s.maxCatchUp(ctx), quiet); err != nil {
		return err
	}
	var ahead time.Duration
	if rolling {
		ahead = forwardBy
	}
	save, err := s.rivalsDay(ctx, id, gs, ahead, report)
	if err != nil {
		return err
	}
	report(play.ForwardStep{Kind: play.StepCalendar})
	// NextDay's first status is the new date, once the calendar has
	// moved; the night's maintenance follows it.
	night := false
	if err := gs.NextDay(func(string) {
		if !night {
			night = true
			report(play.ForwardStep{Kind: play.StepNight})
		}
	}); err != nil {
		return err
	}
	if rolling {
		report(play.ForwardStep{Kind: play.StepGrant})
	}
	newKey, _, err := s.putSnapshot(ctx, l, version, gs.GameDir)
	if err != nil {
		return err
	}
	err = s.saveForward(ctx, l, newKey, game.HostOffset(gs.GameDir), save, userID, game.GameNow(gs.GameDir), ahead)
	if err != nil {
		if errors.Is(err, errLostTurn) {
			s.Blobs.Delete(ctx, newKey)
		}
		return err
	}
	report(play.ForwardStep{Kind: play.StepSaved})
	log.Info("twmp: fast forwarded a day", "universe", id, "by", userID, "key", newKey)
	// As after any save, while the game is still held.
	if s.Referee != nil {
		if j := s.Referee.Look(gs.GameDir, id, "", time.Now()); j != nil {
			if err := j(ctx); err != nil {
				log.Error("twmp: judging the game after a fast forward", "universe", id, "err", err)
			}
			s.judged(ctx, id, newKey)
		}
	}
	return nil
}

// rivalsDay has the rivals, if the game has any due, play the day they
// are owed (Rest, with a rolling game's clock ahead). A failed rival
// stops the fast forward: the failure is kept (it sits out next time, as
// after a call) and the player can try again.
func (s *Service) rivalsDay(ctx context.Context, id string, gs *game.Session, ahead time.Duration,
	report func(play.ForwardStep)) (RivalSave, error) {
	if s.Rivals == nil {
		return nil, nil
	}
	due, err := s.Rivals.Due(ctx, id)
	if err != nil || !due {
		return nil, err
	}
	save, err := s.Rivals.Play(ctx, RivalSlice{UniverseID: id, GameDir: gs.GameDir, Version: gs.Version,
		MaxBusy: s.MaxBusy, Rest: true, Ahead: ahead, Report: report})
	if err != nil && save != nil {
		if serr := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error { return save(ctx, tx) }); serr != nil {
			err = errors.Join(err, serr)
		}
	}
	return save, err
}

// saveForward records key as the game's latest state, with the rivals'
// records, the players' clocks and an audit row, together, only if l
// still holds the turn. The turn stays held: the referee looks next,
// then FastForward releases it.
func (s *Service) saveForward(ctx context.Context, l *lease, key string, offset int, rivals RivalSave,
	userID string, day time.Time, ahead time.Duration) error {
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var one int
		err := tx.QueryRow(ctx, `SELECT 1 FROM universe_turns WHERE universe_id = $1 AND token = $2 FOR UPDATE`,
			l.universeID, l.token).Scan(&one)
		if errors.Is(err, pgx.ErrNoRows) {
			return errLostTurn
		}
		if err != nil {
			return err
		}
		// The game's date moved on: the last day played has ended.
		if _, err := tx.Exec(ctx, `UPDATE universes SET latest_blob = $2, day_offset = $3, last_active_at = now(),
				last_day_ends = least(last_day_ends, now())
			WHERE id = $1`, l.universeID, key, offset); err != nil {
			return err
		}
		// Nobody has played the new day yet, so everyone must before the
		// next. A rolling grant clock moves back by the day, so the next
		// call grants it.
		if _, err := tx.Exec(ctx, `UPDATE universe_members
				SET turns_granted_at = turns_granted_at - make_interval(secs => $2)
			WHERE universe_id = $1`, l.universeID, ahead.Seconds()); err != nil {
			return err
		}
		// A hot seat game keeps its day here too: its new day starts now.
		if _, err := tx.Exec(ctx, `UPDATE universes SET game_day = game_day + 1, day_started_at = now()
			WHERE id = $1 AND day_ends = 'all_done' AND game_day IS NOT NULL`, l.universeID); err != nil {
			return err
		}
		if rivals != nil {
			if err := rivals(ctx, tx); err != nil {
				return err
			}
		}
		d := calendarDate(day)
		if err := saves.Record(ctx, tx, saves.Saved{UniverseID: l.universeID, Key: key, Kind: saves.Forward,
			UserID: userID, Day: &d}); err != nil {
			return err
		}
		return audit.Record(ctx, tx, &userID, audit.GameForward, nil,
			map[string]any{"id": l.universeID, "day": day.Format("2006-01-02")})
	})
}

// blobKey is the universe's latest saved state.
func (s *Service) blobKey(ctx context.Context, id string) (string, error) {
	var key string
	err := s.Pool.QueryRow(ctx, `SELECT coalesce(latest_blob, initial_blob) FROM universes WHERE id = $1`, id).Scan(&key)
	return key, err
}
