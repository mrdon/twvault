// Package news keeps a game's feed between turns: the public news and
// trader rankings that TradeWars 2002 1.03d shows every player.
//
// Where they come from (fog of war, docs/events.md): after each turn is
// saved, a visit (Visit) restores that snapshot into a throwaway
// directory, logs in as the player who just played, and reads what the
// game prints: the Daily Journal at login and the computer's trader
// rankings. Both are shown to any player who logs in or asks, so every
// member may see them. Nothing is read from the game's data files, and
// the visit's copy, with everything else the login showed, is thrown
// away; the real game never sees it.
package news

import (
	"context"
	"io"
	"os"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/twmp/internal/blob"
	"github.com/mrdon/twvault/twmp/internal/snapshot"
	"github.com/mrdon/twvault/twmp/internal/turns"
	"github.com/mrdon/twvault/twmp/internal/universes"
)

// Service reads the news after each turn. It is a turns.Recorder: it is
// told of every saved turn.
type Service struct {
	Pool  *pgxpool.Pool
	Blobs blob.Store
	Bases *snapshot.Bases
	// WorkDir holds the visits' throwaway game directories (a cache).
	WorkDir string

	once sync.Once
	sem  chan struct{} // one visit at a time: each takes a core
	wg   sync.WaitGroup
}

func (s *Service) init() { s.once.Do(func() { s.sem = make(chan struct{}, 1) }) }

// Recorded reads the news of the game as the call left it (the
// rivals' moves after the turn included), in the background.
func (s *Service) Recorded(_ context.Context, r turns.Recording) error {
	s.init()
	key := r.LatestKey
	if key == "" {
		key = r.SnapshotKey
	}
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		if err := s.Read(context.Background(), r.UniverseID, r.UserID, key); err != nil {
			log.Error("twmp: reading the game's news", "universe", r.UniverseID, "err", err)
		}
	}()
	return nil
}

// Wait waits for visits under way to finish (until ctx ends).
func (s *Service) Wait(ctx context.Context) error {
	done := make(chan struct{})
	go func() { s.wg.Wait(); close(done) }()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Read visits the saved state snapshotKey as userID and stores the news
// and rankings it shows.
func (s *Service) Read(ctx context.Context, universeID, userID, snapshotKey string) error {
	s.init()
	s.sem <- struct{}{}
	defer func() { <-s.sem }()
	var version, handle string
	// The trader name fixed on joining: the game knows the player by it.
	if err := s.Pool.QueryRow(ctx, `SELECT u.version, m.trader_name
		FROM universes u JOIN universe_members m ON m.universe_id = u.id
		WHERE u.id = $1 AND m.user_id = $2`, universeID, userID).
		Scan(&version, &handle); err != nil {
		return err
	}
	v, err := universes.GameVersion(version)
	if err != nil {
		return err
	}
	r, err := s.Blobs.Get(ctx, snapshotKey)
	if err != nil {
		return err
	}
	data, err := io.ReadAll(r)
	r.Close()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(s.WorkDir, 0o755); err != nil {
		return err
	}
	dir, err := os.MkdirTemp(s.WorkDir, "visit-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	if err := snapshot.Restore(ctx, s.Bases, data, dir); err != nil {
		return err
	}
	start := time.Now()
	b, err := Visit(ctx, v, dir, handle)
	if err != nil && b == nil {
		return err
	}
	added, serr := SaveNews(ctx, s.Pool, universeID, b.News)
	if serr == nil && b.Rankings != nil {
		serr = SaveStandings(ctx, s.Pool, universeID, userID, b.Rankings.Traders)
	}
	log.Info("twmp: news read", "universe", universeID, "entries", len(b.News), "new", added,
		"ranked", b.Rankings != nil, "took", time.Since(start).Round(time.Millisecond))
	if serr != nil {
		return serr
	}
	return err
}
