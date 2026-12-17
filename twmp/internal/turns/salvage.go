package turns

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mrdon/twvault/internal/log"
)

// Salvage (docs/server.md, "Crashes"). The game writes its files to the
// turn's working directory as the player plays, so a server that dies
// part way through a call leaves the call's game behind, as a BBS's
// disk kept a door's files through a power cut. A restart saves it as
// the call's end would have, from the files and the call's state file
// (callstate.go), instead of throwing the call away and reverting the
// game to its last save (and running that day's maintenance again).
//
// A leftover is only touched once its lease is abandoned: expired, or
// held by a server that no longer holds its presence lock (a crash).
// The lease is then claimed with its own token, in one statement, so
// a player opening the game at the same moment finds it busy for the
// few seconds the save takes, not a reverted game. A lease another
// server still holds (the old container while a deploy overlaps the
// two) is left alone with its directory: that server ends the call
// itself.

// tokenLen is a lease token's length, a UUID's.
const tokenLen = 36

// leftover is what one lease left in a universe's folder: its working
// directory and the files beside it (state, recording, helper PC).
type leftover struct {
	universeID, token string
	forward           bool // a fast forward's, not a call's
	paths             []string
}

// CleanWorkDir saves or removes what turns and fast forwards left in
// the working directory when the server last stopped. Call it at
// startup, after StartPresence (whose first sweep frees the leases of
// servers that have gone), before any Open.
func (s *Service) CleanWorkDir(ctx context.Context) error {
	dirs, err := os.ReadDir(s.WorkDir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, d := range dirs {
		if d.IsDir() {
			s.Salvage(ctx, d.Name())
		}
	}
	return nil
}

// Salvage settles what abandoned leases left in universeID's folder:
// a call's game is saved, a fast forward's work dropped (it is all or
// nothing), and anything whose lease was taken over or whose game was
// deleted removed. It is cheap when there is nothing there. Failures
// are logged; a leftover that can't be saved is dropped, as before
// salvage. It reports whether it freed the game (and told Freed).
func (s *Service) Salvage(ctx context.Context, universeID string) (freed bool) {
	s.once.Do(s.defaults)
	for _, lo := range leftovers(filepath.Join(s.WorkDir, universeID), universeID) {
		ok, err := s.settle(ctx, lo)
		if err != nil {
			log.Error("twmp: settling what a stopped server left", "universe", universeID, "token", lo.token, "err", err)
		}
		freed = freed || ok
	}
	_ = os.Remove(filepath.Join(s.WorkDir, universeID)) // only if empty
	return freed
}

// leftovers groups the entries of a universe's folder by lease.
func leftovers(dir, universeID string) []*leftover {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	byToken := map[string]*leftover{}
	var out []*leftover
	for _, e := range ents {
		name := e.Name()
		rest, forward := strings.CutPrefix(name, "forward-")
		if !forward {
			var ok bool
			if rest, ok = strings.CutPrefix(name, "turn-"); !ok {
				continue
			}
		}
		if len(rest) < tokenLen {
			continue
		}
		tok := rest[:tokenLen]
		lo := byToken[tok]
		if lo == nil {
			lo = &leftover{universeID: universeID, token: tok, forward: forward}
			byToken[tok] = lo
			out = append(out, lo)
		}
		lo.paths = append(lo.paths, filepath.Join(dir, name))
	}
	return out
}

func (lo *leftover) remove() {
	for _, p := range lo.paths {
		if err := os.RemoveAll(p); err != nil {
			log.Error("twmp: removing a leftover", "path", p, "err", err)
		}
	}
}

// settle deals with one leftover; freed if it held the game until now.
func (s *Service) settle(ctx context.Context, lo *leftover) (freed bool, err error) {
	l, userID, held, err := s.claim(ctx, lo.universeID, lo.token)
	switch {
	case err != nil:
		return false, err
	case held:
		return false, nil // another server's live turn
	case l == nil:
		lo.remove() // taken over, or the game deleted: nothing to save
		return false, nil
	}
	dir := filepath.Join(s.WorkDir, lo.universeID, "turn-"+lo.token)
	if !lo.forward {
		// A suspended call whose player didn't come back, perhaps part
		// way through being rebuilt: the suspension's files stand.
		normalizeSuspended(dir)
	}
	if lo.forward {
		log.Info("twmp: dropped a fast forward a stopped server left", "universe", lo.universeID)
	} else if err := s.salvageCall(ctx, l, userID, dir); err != nil {
		log.Error("twmp: COULD NOT SALVAGE a call a stopped server left; the game goes back to its last save",
			"universe", lo.universeID, "user", userID, "err", err)
	}
	// Saved (finish released it) or not: the lease and files go.
	err = l.release(context.Background(), s.Pool)
	lo.remove()
	if s.Freed != nil {
		s.Freed(lo.universeID, userID)
	}
	return true, err
}

// claim takes over the abandoned lease universeID/token for this
// server. It returns the lease if it did, held if the lease is live
// (another server's turn), or neither if there is no such lease.
func (s *Service) claim(ctx context.Context, universeID, token string) (l *lease, userID string, held bool, err error) {
	err = s.Pool.QueryRow(ctx, `UPDATE universe_turns t
		SET expires_at = now() + make_interval(secs => $3), server_id = nullif($4::integer, 0),
		    suspended_at = NULL, -- its player can no longer resume it (resumeLease)
		    phase = 'saving' -- nobody is on: the call is saved as left, or dropped
		WHERE t.universe_id::text = $1 AND t.token::text = $2
		  AND (t.expires_at <= now() OR t.server_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM pg_locks k
			WHERE k.locktype = 'advisory' AND k.granted AND k.objsubid = 2
			  AND k.database = (SELECT oid FROM pg_database WHERE datname = current_database())
			  AND k.classid = $5::oid AND k.objid = t.server_id::oid))
		RETURNING t.user_id::text`, universeID, token, s.LeaseTTL.Seconds(), s.Presence.ID(),
		int32(presenceClass)).Scan(&userID)
	if err == nil {
		return &lease{universeID: universeID, token: token}, userID, false, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, "", false, err
	}
	err = s.Pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM universe_turns
		WHERE universe_id::text = $1 AND token::text = $2)`, universeID, token).Scan(&held)
	return nil, "", held, err
}

// salvageCall saves the game in dir as the call's end would have,
// holding its lease l.
func (s *Service) salvageCall(ctx context.Context, l *lease, userID, dir string) error {
	st, err := readCallState(dir)
	switch {
	case err != nil:
		return fmt.Errorf("the call's state: %w", err)
	case st.UserID != userID:
		return fmt.Errorf("the call's state is for %s", st.UserID)
	case !st.CaughtUp:
		return errors.New("the server stopped during the missed nights' maintenance")
	}
	if err := s.saneFiles(ctx, l.universeID, dir); err != nil {
		return err
	}
	var end Judgement
	if s.Referee != nil {
		end = s.Referee.Look(dir, l.universeID, userID, time.Now())
	}
	key, size, err := s.putSnapshot(ctx, l, st.Version, dir)
	if err != nil {
		return err
	}
	// No rivals: they play after the next call that ends cleanly.
	c := st.callLog()
	c.salvaged = true
	if err := l.finish(ctx, s.Pool, key, st.turnsLeft(), st.doneDay(), st.Granted, false, c,
		dayRecordOf(dir), nil); err != nil {
		s.Blobs.Delete(ctx, key)
		return err
	}
	log.Info("twmp: salvaged a call a stopped server left", "universe", l.universeID, "key", key, "bytes", size,
		"started", st.Started)
	if end != nil {
		if err := end(ctx); err != nil {
			log.Error("twmp: judging the game", "universe", l.universeID, "err", err)
		}
		s.judged(ctx, l.universeID, key)
	}
	return nil
}

// saneFiles checks the game in dir before it is saved: the server may
// have died in the middle of a write. A cheap check, not a proof: every
// data file the call started with is still there and no shorter (1.03d's
// are arrays of fixed-size records, which a crash can tear but not
// shorten unless it was rewriting the file). Only the referee reads
// the files' layout (architecture_test.go), so this goes by sizes.
func (s *Service) saneFiles(ctx context.Context, universeID, dir string) error {
	var key string
	if err := s.Pool.QueryRow(ctx, `SELECT coalesce(latest_blob, initial_blob) FROM universes WHERE id::text = $1`,
		universeID).Scan(&key); err != nil {
		return err
	}
	start, err := os.MkdirTemp("", "twmp-check-") // not in WorkDir: nothing would clear it after a crash
	if err != nil {
		return err
	}
	defer os.RemoveAll(start)
	if err := s.restore(ctx, key, start); err != nil {
		return err
	}
	ents, err := os.ReadDir(start)
	if err != nil {
		return err
	}
	for _, e := range ents {
		if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".dat") {
			continue
		}
		was, err := e.Info()
		if err != nil {
			return err
		}
		now, err := os.Stat(filepath.Join(dir, e.Name()))
		if err != nil {
			return fmt.Errorf("damaged game: %w", err)
		}
		if now.Size() < was.Size() {
			return fmt.Errorf("damaged game: %s is %d bytes, was %d", e.Name(), now.Size(), was.Size())
		}
	}
	return nil
}
