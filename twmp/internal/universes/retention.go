package universes

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mrdon/twvault/internal/log"
)

// Expire deletes universes nobody has touched for maxIdle: the row (and
// its members, by cascade), then its blobs and any scratch directory.
// The row goes first because it is the record of what exists; a blob
// left behind by a failed delete is an orphan that the next run removes.
// Universes still waiting for or running their Big Bang are left alone.
// It returns how many universes were deleted.
func (s *Service) Expire(ctx context.Context, maxIdle time.Duration) (int, error) {
	rows, err := s.Pool.Query(ctx, `DELETE FROM universes
		WHERE last_active_at < now() - make_interval(secs => $1) AND status IN ('ready', 'failed')
		RETURNING id::text, name`, maxIdle.Seconds())
	if err != nil {
		return 0, err
	}
	type gone struct{ ID, Name string }
	deleted, err := pgx.CollectRows(rows, pgx.RowToStructByPos[gone])
	if err != nil {
		return 0, err
	}
	for _, g := range deleted {
		log.Info("twmp: deleted idle universe", "universe", g.ID, "name", g.Name, "idle_for", maxIdle)
		s.removeFiles(ctx, g.ID)
	}
	return len(deleted), s.removeOrphans(ctx)
}

// removeFiles deletes a universe's blobs and scratch directory. Errors
// are logged, not returned: the orphan sweep retries them.
func (s *Service) removeFiles(ctx context.Context, id string) {
	keys, err := s.Blobs.List(ctx, universePrefix(id))
	if err != nil {
		log.Error("twmp: list blobs", "universe", id, "err", err)
		return
	}
	for _, k := range keys {
		if err := s.Blobs.Delete(ctx, k); err != nil {
			log.Error("twmp: delete blob", "key", k, "err", err)
		}
	}
	if s.WorkDir != "" {
		if err := os.RemoveAll(filepath.Join(s.WorkDir, id)); err != nil {
			log.Error("twmp: delete work dir", "universe", id, "err", err)
		}
	}
}

// removeOrphans deletes blobs of universes that no longer exist.
func (s *Service) removeOrphans(ctx context.Context) error {
	keys, err := s.Blobs.List(ctx, "universes/")
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, k := range keys {
		id, _, _ := strings.Cut(strings.TrimPrefix(k, "universes/"), "/")
		if seen[id] {
			continue
		}
		seen[id] = true
		var exists bool
		if err := s.Pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM universes WHERE id::text = $1)`,
			id).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			log.Info("twmp: removing orphaned universe files", "universe", id)
			s.removeFiles(ctx, id)
		}
	}
	return nil
}

func universePrefix(id string) string { return "universes/" + id + "/" }

// StartExpiry deletes idle universes now and then every interval until
// ctx ends, reading the retention period from Limits each time (0 keeps
// games forever).
func (s *Service) StartExpiry(ctx context.Context, every time.Duration) {
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		t := time.NewTicker(every)
		defer t.Stop()
		for {
			s.expireOnce(ctx)
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	}()
}

func (s *Service) expireOnce(ctx context.Context) {
	lim, err := s.limits(ctx)
	if err != nil {
		if ctx.Err() == nil {
			log.Error("twmp: read retention", "err", err)
		}
		return
	}
	if lim.Retention <= 0 {
		return
	}
	n, err := s.Expire(ctx, lim.Retention)
	if err != nil && ctx.Err() == nil {
		log.Error("twmp: expire universes", "err", err)
	} else if n > 0 {
		log.Info("twmp: expired universes", "count", n)
	}
}

// RemoveFiles deletes a deleted universe's blobs and scratch directory
// (admin.DeleteUniverse removes the row). Anything it misses is picked up
// by the next expiry sweep as an orphan.
func (s *Service) RemoveFiles(ctx context.Context, id string) { s.removeFiles(ctx, id) }
