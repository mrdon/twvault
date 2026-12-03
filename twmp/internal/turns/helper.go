package turns

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mrdon/twvault/internal/dos"
	"github.com/mrdon/twvault/internal/game"
	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/twmp/internal/helpers"
	"github.com/mrdon/twvault/twmp/internal/snapshot"
)

// A turn played through a helper puts the player at the helper's PC
// (twvault's game.Session.Helper): the screen is that PC's, rendered
// (UTF-8 with 24-bit colour, not the door's CP437), and keys go to its
// keyboard. The helper's files are the player's own record of the
// universe (what they have seen), so they are restored before the turn
// and saved after it, per player and game, as a write-once blob.

// helperRun is the helper side of a turn.
type helperRun struct {
	h    helpers.Helper
	g    game.Helper
	dir  string // the helper PC's C:, beside the turn's game directory
	game string // the universe's name, which its data file is named after
	base snapshot.Base
}

// LocalScreen reports whether the turn's screen is a helper PC's
// rendered screen rather than the game's own CP437 output.
func (t *Turn) LocalScreen() bool { return t.helper != nil }

// setUpHelper unpacks the player's helper files (or a fresh setup, on
// their first turn with it) and puts the session at the helper's PC.
func (t *Turn) setUpHelper(ctx context.Context, status func(string)) error {
	hr := t.helper
	g, err := hr.h.Game()
	if err != nil {
		return err
	}
	status("Starting " + g.Name + "...")
	if hr.base, err = t.svc.Bases.EnsureHelper(ctx, g.ID); err != nil {
		return fmt.Errorf("set up %s: %w", g.Name, err)
	}
	key, err := helperDataKey(ctx, t.svc.Pool, t.lease.universeID, t.userID, hr.h.Key)
	if err != nil {
		return err
	}
	if key == "" {
		err = hr.base.CopyTo(hr.dir)
	} else {
		err = t.svc.restore(ctx, key, hr.dir)
	}
	if err != nil {
		return fmt.Errorf("restore %s's files: %w", g.Name, err)
	}
	if g.CanReadyForGame() {
		// On the first call, the helper is told the game's name and size
		// once, so no call stops at its data file picker or menu. Files
		// saved before this was done keep data file 1, which still works.
		if key == "" {
			status("Setting up " + g.Name + " for this game...")
			hg := game.HelperGame{DataFile: helpers.DataFile(hr.game), Sectors: universeSectors}
			if err := g.ReadyForGame(hr.dir, hg, nil); err != nil {
				return err
			}
		}
		g = g.ReadiedForGame()
	}
	hr.g = g
	t.gs.Helper, t.gs.HelperDir = &hr.g, hr.dir
	t.gs.HelperStarted = func(m *dos.Machine) { m.MaxBusy = t.svc.MaxBusy }
	return nil
}

// saveHelper stores the helper's files as the player's latest for this
// game, and drops the blob they replace.
func (t *Turn) saveHelper(ctx context.Context) error {
	hr := t.helper
	if hr.g.ID == "" {
		return nil // never set up
	}
	data, err := snapshot.Pack(hr.dir, hr.base)
	if err != nil {
		return err
	}
	// The lease token is unique to the turn, so the key is never reused.
	key := fmt.Sprintf("universes/%s/helpers/%s/%s-%s.zip", t.lease.universeID, t.userID, hr.h.Key, t.lease.token)
	if err := t.svc.Blobs.Put(ctx, key, bytes.NewReader(data)); err != nil {
		return err
	}
	var old *string
	err = t.svc.Pool.QueryRow(ctx, `WITH prev AS (
			SELECT blob_key FROM universe_helper_data WHERE universe_id = $1 AND user_id = $2 AND helper = $3)
		INSERT INTO universe_helper_data (universe_id, user_id, helper, blob_key) VALUES ($1, $2, $3, $4)
		ON CONFLICT (universe_id, user_id, helper) DO UPDATE SET blob_key = EXCLUDED.blob_key, saved_at = now()
		RETURNING (SELECT blob_key FROM prev)`, t.lease.universeID, t.userID, hr.h.Key, key).Scan(&old)
	if err != nil {
		t.svc.Blobs.Delete(ctx, key)
		return err
	}
	if old != nil && *old != key {
		if err := t.svc.Blobs.Delete(ctx, *old); err != nil {
			log.Error("twmp: drop old helper files", "key", *old, "err", err)
		}
	}
	log.Info("twmp: helper files saved", "universe", t.lease.universeID, "key", key, "bytes", len(data))
	return nil
}

// helperDataKey is the blob of the player's saved helper files, "" if
// there are none yet.
func helperDataKey(ctx context.Context, db *pgxpool.Pool, universeID, userID, helper string) (string, error) {
	var key string
	err := db.QueryRow(ctx, `SELECT blob_key FROM universe_helper_data
		WHERE universe_id = $1 AND user_id = $2 AND helper = $3`, universeID, userID, helper).Scan(&key)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return key, err
}

// universeSectors is a 1.03d universe's size, which never varies.
const universeSectors = 1000

// escTimeout is how long a lone ESC waits to see whether it starts an
// escape sequence (an arrow or function key), as cmd/twvault does.
const escTimeout = 30 * time.Millisecond

// keyFeed types what a terminal sends on a PC keyboard: escape
// sequences become the BIOS keystrokes (scan codes) the key would make,
// which a helper's menus need, unlike a door reading a serial line.
type keyFeed struct {
	in *dos.Input

	mu    sync.Mutex
	d     dos.KeyDecoder
	timer *time.Timer
}

func (k *keyFeed) feed(p []byte) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.timer != nil {
		k.timer.Stop()
		k.timer = nil
	}
	k.d.FeedTo(k.in, p)
	if k.d.Pending() {
		k.timer = time.AfterFunc(escTimeout, func() {
			k.mu.Lock()
			defer k.mu.Unlock()
			k.d.FlushTo(k.in)
		})
	}
}

// removeHelperDir clears the helper PC's directory after the turn.
func (t *Turn) removeHelperDir() {
	if t.helper == nil {
		return
	}
	if err := os.RemoveAll(t.helper.dir); err != nil {
		log.Error("twmp: remove helper dir", "dir", t.helper.dir, "err", err)
	}
}
