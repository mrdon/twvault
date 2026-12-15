package universes

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mrdon/twvault/internal/game"
	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/internal/tw103d/settings"
	"github.com/mrdon/twvault/twmp/internal/blob"
	"github.com/mrdon/twvault/twmp/internal/mods"
	"github.com/mrdon/twvault/twmp/internal/sitecfg"
	"github.com/mrdon/twvault/twmp/internal/snapshot"
)

// Service creates universes and runs their Big Bangs one at a time in
// the background: each is a few seconds to a minute of emulated CPU, and
// a queue keeps a burst of new games from starving the server.
type Service struct {
	Pool  *pgxpool.Pool
	Blobs blob.Store
	// WorkDir holds scratch game directories while a Big Bang runs. It
	// is a cache: the blob is the durable copy.
	WorkDir string
	// Bases holds the pristine installs that universes' blobs are
	// snapshots of.
	Bases *snapshot.Bases
	Bang  BangFunc
	Mods  mods.Catalog
	// Limits returns the current caps and retention. It is called on
	// each use, so an admin's change applies at once. nil means none.
	Limits func(context.Context) (Limits, error)

	queue chan string
	once  sync.Once
	wg    sync.WaitGroup
}

// Limits bound how many games exist and how long idle ones are kept, so
// thousands of abandoned games can't pile up. 0 means no limit.
type Limits struct {
	MaxPerUser int
	MaxTotal   int
	Retention  time.Duration
}

// LimitsFrom reads the limits from the admin-changeable site settings.
func LimitsFrom(st *sitecfg.Store) func(context.Context) (Limits, error) {
	return func(ctx context.Context) (Limits, error) {
		var l Limits
		var days int
		var err error
		if l.MaxPerUser, err = st.Int(ctx, sitecfg.MaxGamesPerUser); err != nil {
			return l, err
		}
		if l.MaxTotal, err = st.Int(ctx, sitecfg.MaxGames); err != nil {
			return l, err
		}
		if days, err = st.Int(ctx, sitecfg.GameRetentionDays); err != nil {
			return l, err
		}
		l.Retention = time.Duration(days) * 24 * time.Hour
		return l, nil
	}
}

func (s *Service) limits(ctx context.Context) (Limits, error) {
	if s.Limits == nil {
		return Limits{}, nil
	}
	return s.Limits(ctx)
}

// InitialKey is the blob key of a universe's initial files.
func InitialKey(id string) string { return "universes/" + id + "/initial.zip" }

// RestoreInitial unpacks the universe's initial files into dst (empty
// or not there yet), giving the game directory as it was after the Big
// Bang.
func (s *Service) RestoreInitial(ctx context.Context, id, dst string) error {
	r, err := s.Blobs.Get(ctx, InitialKey(id))
	if err != nil {
		return err
	}
	data, err := io.ReadAll(r)
	r.Close()
	if err != nil {
		return err
	}
	return snapshot.Restore(ctx, s.Bases, data, dst)
}

// Create records a new universe owned by ownerID and queues its Big Bang.
func (s *Service) Create(ctx context.Context, ownerID string, spec Spec) (string, error) {
	if err := spec.Check(s.Mods); err != nil {
		return "", err
	}
	if spec.Mods == nil {
		spec.Mods = []string{}
	}
	if spec.Fixes == nil {
		spec.Fixes = []string{}
	}
	if spec.Settings == nil {
		spec.Settings = settings.Values{}
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)
	// Serialise creates so two at once can't both slip under a limit.
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('twmp:universes:create'))`); err != nil {
		return "", err
	}
	lim, err := s.limits(ctx)
	if err != nil {
		return "", err
	}
	if err := checkLimits(ctx, tx, ownerID, lim.MaxPerUser, lim.MaxTotal); err != nil {
		return "", err
	}
	id, err := insert(ctx, tx, ownerID, spec)
	if err != nil {
		return "", err
	}
	if err := insertRivals(ctx, tx, id, ownerID, spec.Rivals); err != nil {
		return "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return "", err
	}
	s.enqueue(id)
	return id, nil
}

// Retry queues a failed Big Bang again.
func (s *Service) Retry(ctx context.Context, id string) error {
	tag, err := s.Pool.Exec(ctx, `UPDATE universes SET status = 'new', status_detail = ''
		WHERE id = $1 AND status = 'failed'`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 1 {
		s.enqueue(id)
	}
	return nil
}

// Start runs the Big Bang worker until ctx ends, first re-queuing any
// universe a restart left unfinished.
func (s *Service) Start(ctx context.Context) error {
	s.init()
	ids, err := pending(ctx, s.Pool)
	if err != nil {
		return err
	}
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		for {
			select {
			case <-ctx.Done():
				return
			case id := <-s.queue:
				s.run(ctx, id)
			}
		}
	}()
	for _, id := range ids {
		s.enqueue(id)
	}
	return nil
}

// Wait blocks until the worker has stopped (after Start's ctx ends).
func (s *Service) Wait() { s.wg.Wait() }

func (s *Service) init() {
	s.once.Do(func() { s.queue = make(chan string, 1024) })
}

// enqueue never blocks a request: if the queue is somehow full, the
// universe stays "new" and the next restart picks it up.
func (s *Service) enqueue(id string) {
	s.init()
	select {
	case s.queue <- id:
	default:
		log.Error("twmp: big bang queue full", "universe", id)
	}
}

func (s *Service) run(ctx context.Context, id string) {
	err := s.bang(ctx, id)
	if err == nil {
		return
	}
	log.Error("twmp: big bang failed", "universe", id, "err", err)
	if ctx.Err() != nil {
		return // shutting down: stays "banging" and is redone at restart
	}
	if err := setStatus(context.Background(), s.Pool, id, StatusFailed, "The Big Bang didn't finish."); err != nil {
		log.Error("twmp: big bang status", "universe", id, "err", err)
	}
}

func (s *Service) bang(ctx context.Context, id string) error {
	u, err := Get(ctx, s.Pool, id, "")
	if err != nil {
		return err
	}
	if u.Status == StatusReady {
		return nil
	}
	key := InitialKey(id)
	// A restart after the blob was written but before the row was
	// updated: the blob is write-once, so just record it.
	if r, err := s.Blobs.Get(ctx, key); err == nil {
		r.Close()
		return setReady(ctx, s.Pool, id, key, nil)
	}
	if err := setStatus(ctx, s.Pool, id, StatusBanging, "Starting the Big Bang..."); err != nil {
		return err
	}
	dir := filepath.Join(s.WorkDir, id)
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	status := func(msg string) {
		if err := setStatus(ctx, s.Pool, id, StatusBanging, msg); err != nil {
			log.Error("twmp: big bang status", "universe", id, "err", err)
		}
	}
	data, err := s.Bang(ctx, s.Bases, dir, Edits{Settings: u.Settings, Ships: u.Ships, Mods: u.Mods, Fixes: u.Fixes}, status)
	if err != nil {
		return fmt.Errorf("big bang: %w", err)
	}
	if err := s.Blobs.Put(ctx, key, bytes.NewReader(data)); err != nil && !errors.Is(err, blob.ErrExists) {
		return err
	}
	log.Info("twmp: universe ready", "universe", id, "bytes", len(data))
	offset := game.HostOffset(filepath.Join(dir, Version))
	return setReady(ctx, s.Pool, id, key, &offset)
}
