package turns

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mrdon/twvault/internal/game"
	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/twmp/internal/play"
	"github.com/mrdon/twvault/twmp/internal/saves"
)

// Computer rivals play only because a human did (docs/server.md,
// "Rivals"), so no timer or background job ever wakes a game nobody
// plays. A player's first call of a game day starts with a short slice
// (Before), so the day has begun for everyone when they arrive; right
// after a turn is saved, in the same working directory, while the turn
// is still held, the rivals play the rest of their day. The player's
// screen has already ended; someone pressing Play meanwhile finds the
// game busy, as with any held turn. turns knows nothing of how rivals
// play: main wires in the Rivals hook.

// Rivals plays a game's rivals.
type Rivals interface {
	// Due says whether the game has rivals to play after a turn. Only
	// then is the turn kept after the player's save; a game without
	// any releases it with the save, as it always did.
	Due(ctx context.Context, universeID string) (bool, error)
	// Play plays the rivals of the game in s.GameDir, which the caller
	// holds. It returns how to record what the slice did (the rivals'
	// clocks, whose turn is next) in the transaction that records its
	// snapshot, or nil if no rival played and there is nothing to save.
	// On an error the game's files are discarded with the working
	// directory, but a save returned with it is still recorded, on its
	// own (e.g. the order turned past the rival that failed, and why).
	Play(ctx context.Context, s RivalSlice) (RivalSave, error)
}

// RivalSlice is what the hook is given: the game, as the turn left it.
type RivalSlice struct {
	UniverseID string
	GameDir    string
	Version    game.Version
	// MaxBusy is the share of a core each program may use, as a turn's.
	MaxBusy float64
	// Before asks for the short slice at the start of a player's
	// call: the per-play turn and time limits, so the player waits only
	// a few seconds. Otherwise the rivals play the rest of the day they
	// are owed.
	Before bool
	// Rest is a slice before a fast forward (forward.go): the players
	// have spent their day, and turns left at the night are lost.
	Rest bool
	// Ahead is how far a fast forward moves a rolling game's clock:
	// the rivals' grants count it as time that has passed.
	Ahead time.Duration
	// Report, if set, gets the rivals' steps (play.StepRivals, then
	// play.StepRival for each as it starts and ends): a fast forward's
	// progress.
	Report func(play.ForwardStep)
}

// RivalSave records a slice in the transaction that saves its
// snapshot.
type RivalSave func(ctx context.Context, tx pgx.Tx) error

// playRivals runs the rivals' slice and, if any played, saves the game
// as a new snapshot and shows the referee it. Any failure is logged
// and loses only the slice: the player's turn is already saved. The
// caller releases the turn whatever happens here.
func (t *Turn) playRivals(report func(play.ForwardStep)) {
	ctx := context.Background()
	id := t.lease.universeID
	start := time.Now()
	// The watch that kept the turn held ended with the call: a slice of
	// several rivals' whole days can outlast one lease (10 minutes),
	// and the rivals' save would then find the turn lost.
	stop := t.svc.holdLease(ctx, t.lease)
	defer stop()
	key, err := t.rivalSlice(ctx, report)
	if err != nil {
		log.Error("twmp: rivals", "universe", id, "err", err)
		return
	}
	if key == "" {
		return
	}
	t.mu.Lock()
	t.rivalsKey = key
	t.mu.Unlock()
	log.Info("twmp: rivals saved", "universe", id, "key", key, "took", time.Since(start))
	// As for a player's turn; with no player to judge first.
	if t.svc.Referee == nil {
		return
	}
	if j := t.svc.Referee.Look(t.gs.GameDir, id, "", time.Now()); j != nil {
		if err := j(ctx); err != nil {
			log.Error("twmp: judging the game after its rivals", "universe", id, "err", err)
		}
		t.svc.judged(ctx, id, key)
	}
}

// rivalSlice plays the rivals under the game's lock and saves what they
// did, returning the snapshot's key ("" if none played).
func (t *Turn) rivalSlice(ctx context.Context, report func(play.ForwardStep)) (string, error) {
	svc := t.svc
	// The turn was held all along; refreshing it makes sure it still is
	// before any work, and gives the slice the whole lease.
	if err := t.lease.refresh(ctx, svc.Pool, svc.LeaseTTL); err != nil {
		return "", err
	}
	release, err := t.gs.Lock()
	if err != nil {
		return "", err
	}
	defer release()
	save, err := svc.Rivals.Play(ctx, RivalSlice{UniverseID: t.lease.universeID, GameDir: t.gs.GameDir,
		Version: t.gs.Version, MaxBusy: svc.MaxBusy, Report: report})
	if err != nil {
		if save != nil {
			err = errors.Join(err, t.lease.saveRivals(ctx, svc, saves.Saved{}, save))
		}
		return "", err
	}
	if save == nil {
		return "", nil
	}
	report(play.ForwardStep{Kind: play.StepSaveRivals})
	key, _, err := t.putSnapshot(ctx)
	if err != nil {
		return "", err
	}
	day := calendarDate(game.GameNow(t.gs.GameDir))
	rec := saves.Saved{UniverseID: t.lease.universeID, Key: key, Kind: saves.Rivals, UserID: t.userID, Day: &day}
	if err := t.lease.saveRivals(ctx, svc, rec, save); err != nil {
		if errors.Is(err, errLostTurn) {
			svc.Blobs.Delete(ctx, key)
		}
		return "", err
	}
	return key, nil
}

// saveRivals records rec.Key as the universe's latest state (none for a
// failed slice: ""), with the slice's own records, only if this lease
// still holds the turn. The turn stays held: the referee looks next,
// then run releases it.
func (l *lease) saveRivals(ctx context.Context, svc *Service, rec saves.Saved, save RivalSave) error {
	key := rec.Key
	tx, err := svc.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var one int
	err = tx.QueryRow(ctx, `SELECT 1 FROM universe_turns WHERE universe_id = $1 AND token = $2 FOR UPDATE`,
		l.universeID, l.token).Scan(&one)
	if errors.Is(err, pgx.ErrNoRows) {
		return errLostTurn
	}
	if err != nil {
		return err
	}
	if key != "" {
		if _, err := tx.Exec(ctx, `UPDATE universes SET latest_blob = $2 WHERE id = $1`, l.universeID, key); err != nil {
			return err
		}
	}
	if err := save(ctx, tx); err != nil {
		return err
	}
	if key != "" {
		if err := saves.Record(ctx, tx, rec); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// RivalsKey is the blob key of the snapshot the rivals saved after the
// turn ("" if none).
func (t *Turn) RivalsKey() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.rivalsKey
}

// rivalsDue says whether rivals will play after this turn's save; a
// failure to tell is logged and counts as no, so the turn is released
// with the save as without rivals.
func (t *Turn) rivalsDue(ctx context.Context) bool {
	if t.svc.Rivals == nil {
		return false
	}
	due, err := t.svc.Rivals.Due(ctx, t.lease.universeID)
	if err != nil {
		log.Error("twmp: are rivals due", "universe", t.lease.universeID, "err", err)
	}
	return due && err == nil
}

// rivalsFirst plays the short slice before the player's call, in the
// game directory the call holds, on the first call of a game day
// (nights caught up): the rivals' day begins before the player's, as it
// would on a BBS where others had called first. What it records (the
// rivals' order, clocks and errors) is saved with the turn (save). A
// rival that fails is benched as after a turn; the files stand, as the
// game saved them when its carrier dropped.
func (t *Turn) rivalsFirst(status func(string)) {
	ctx := context.Background()
	if !t.rivalsDue(ctx) {
		return
	}
	status("The other traders are making their moves...")
	save, err := t.svc.Rivals.Play(ctx, RivalSlice{UniverseID: t.lease.universeID, GameDir: t.gs.GameDir,
		Version: t.gs.Version, MaxBusy: t.svc.MaxBusy, Before: true})
	if err != nil {
		log.Error("twmp: rivals before a call", "universe", t.lease.universeID, "err", err)
	}
	t.mu.Lock()
	t.rivalsBefore = save
	t.mu.Unlock()
}
