package turns

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mrdon/twvault/internal/game"
	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/twmp/internal/saves"
)

// LoadSave puts save seq back as the game's current state, for actorID
// (the owner: the web app checks), with time frozen at the save
// (package saves; docs/server.md, "Saves"). The save's game is unpacked,
// its calendar moved back by the host days since it was saved, so it
// resumes on the save's date with no nights to catch up, and packed as
// a new save, under the game's lease.
func (s *Service) LoadSave(ctx context.Context, universeID string, seq int, actorID string) error {
	s.once.Do(s.defaults)
	// Shutdown waits for it, as for a fast forward.
	s.mu.Lock()
	if s.closing {
		s.mu.Unlock()
		return ErrShuttingDown
	}
	s.wg.Add(1)
	s.mu.Unlock()
	defer s.wg.Done()
	sv, err := saves.Check(ctx, s.Pool, universeID, seq)
	if err != nil {
		return err
	}
	var version string
	if err := s.Pool.QueryRow(ctx, `SELECT version FROM universes WHERE id = $1`, universeID).Scan(&version); err != nil {
		return err
	}
	// A call a crashed server left is saved first, as for a call:
	// otherwise its lease keeps the game held.
	s.Salvage(ctx, universeID)
	l, err := takeFree(ctx, s.Pool, universeID, actorID, s.LeaseTTL, s.Presence.ID())
	if err != nil {
		return err
	}
	ctx = context.WithoutCancel(ctx) // once held, it finishes
	defer func() {
		if err := l.release(context.Background(), s.Pool); err != nil {
			log.Error("twmp: release after a load", "universe", universeID, "err", err)
		}
	}()
	// Named as a fast forward's work: should the server stop part way,
	// salvage drops it and frees the game, as the load is all or nothing.
	dir := filepath.Join(s.WorkDir, universeID, "forward-"+l.token)
	defer func() {
		os.RemoveAll(dir)
		_ = os.Remove(filepath.Dir(dir))
	}()
	if err := s.restore(ctx, sv.Key, dir); err != nil {
		return err
	}
	days := 0
	if sv.SavedAt != nil {
		days = game.DaysSince(*sv.SavedAt)
	}
	if err := game.SetEraBack(dir, days); err != nil {
		return err
	}
	key, _, err := s.putSnapshot(ctx, l, version, dir)
	if err != nil {
		return err
	}
	err = (&saves.Store{Pool: s.Pool}).Load(ctx, saves.Loading{UniverseID: universeID, Seq: seq, ActorID: actorID,
		Token: l.token, Key: key, Offset: game.HostOffset(dir), Days: days})
	if err != nil {
		s.Blobs.Delete(ctx, key)
		return err
	}
	log.Info("twmp: save loaded", "universe", universeID, "seq", seq, "as", key, "days back", days)
	return nil
}

// takeFree claims the turn only if nobody holds it at all: not even a
// lease that expired, whose call salvage hasn't saved yet. The refusal
// says whether a suspended call is waiting (saves.Refusal).
func takeFree(ctx context.Context, db *pgxpool.Pool, universeID, userID string, ttl time.Duration, server int32) (*lease, error) {
	tok := newToken()
	err := db.QueryRow(ctx, `INSERT INTO universe_turns (universe_id, user_id, token, expires_at, server_id)
		VALUES ($1, $2, $3, now() + make_interval(secs => $4), nullif($5::integer, 0))
		ON CONFLICT (universe_id) DO NOTHING RETURNING token::text`, universeID, userID, tok, ttl.Seconds(), server).Scan(&tok)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, saves.Refusal(ctx, db, universeID)
	}
	if err != nil {
		return nil, err
	}
	return &lease{universeID: universeID, token: tok}, nil
}
