package universes

import (
	"context"
	"path/filepath"

	"github.com/mrdon/twvault/internal/game"
	"github.com/mrdon/twvault/internal/tw103d/fixes"
	"github.com/mrdon/twvault/internal/tw103d/settings"
	"github.com/mrdon/twvault/twmp/internal/snapshot"
)

// Edits are what the creator chose to change from a fresh Big Bang.
type Edits struct {
	Settings settings.Values
	Ships    Ships
	Mods     []string // add-on ids, installed into the game directory
	Fixes    []string // bug fixes (internal/tw103d/fixes IDs) to patch in
}

// BangFunc makes a new universe's files in workDir (a fresh, empty
// directory) with the given edits, and returns them as a snapshot (see
// package snapshot). Tests swap in a fast fake; Bang is the real thing.
type BangFunc func(ctx context.Context, bases *snapshot.Bases, workDir string, e Edits, status func(string)) ([]byte, error)

// Bang starts from a pristine install of TradeWars 2002 v1.03d
// (registered when the server has the code: see GameVersion), runs its
// first-use setup (BIGBANG, then the first EXTERN) on the emulator,
// applies the settings to TWDATA.DAT as TEDIT would and the ship edits,
// and packs what that changed as a snapshot of the install: the
// universe's initial state. Restore it to get a game directory the
// emulator can run.
//
// A universe with renamed ship classes or bug fixes has patched game
// programs. They differ from the install, so its snapshot holds its
// own copies, and every session, replay and fork of it runs exactly
// those (a recording's dir_sha256 covers them); other universes keep
// the stock programs from the shared install.
func Bang(ctx context.Context, bases *snapshot.Bases, workDir string, e Edits, status func(string)) ([]byte, error) {
	v, err := GameVersion(Version)
	if err != nil {
		return nil, err
	}
	status("Installing " + v.Title() + "...")
	base, err := bases.Ensure(ctx, Version)
	if err != nil {
		return nil, err
	}
	gameDir := filepath.Join(workDir, Version) // the same whether registered or not
	if err := base.CopyTo(gameDir); err != nil {
		return nil, err
	}
	s := &game.Session{Version: v, GameDir: gameDir, Caller: game.Caller{Name: "twmp", Node: 1}}
	if err := s.Prepare(status); err != nil {
		return nil, err
	}
	// After EXTERN: the settings are the sysop's, and maintenance may
	// rewrite parts of the general record.
	if err := settings.Write(s.GameDir, e.Settings); err != nil {
		return nil, err
	}
	if err := e.Ships.apply(s.GameDir); err != nil {
		return nil, err
	}
	// After the ship names: renaming needs the stock programs, while the
	// fixes check only the bytes they change.
	if err := fixes.Apply(s.GameDir, e.Fixes); err != nil {
		return nil, err
	}
	// The add-ons' programs go in the game directory, so the snapshot
	// carries them; they first run at the next night's maintenance.
	if len(e.Mods) > 0 {
		if err := s.SetMods(e.Mods, status); err != nil {
			return nil, err
		}
	}
	return snapshot.Pack(s.GameDir, base)
}
