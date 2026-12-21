package universes

import (
	"context"
	"path/filepath"
	"strings"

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
	// Before the first run, so the game's own records start in its year.
	if err := game.SetYear(gameDir, CalendarYear); err != nil {
		return nil, err
	}
	s := &game.Session{Version: v, GameDir: gameDir, Caller: game.Caller{Name: "twmp", Node: 1}}
	if err := s.Prepare(status); err != nil {
		return nil, err
	}
	// Ship names first: renaming refuses anything but the stock
	// programs, while the settings' program patches (login tax, port
	// regrowth) and the fixes check only the bytes they change.
	if err := e.Ships.apply(s.GameDir); err != nil {
		return nil, err
	}
	// After EXTERN: the settings are the sysop's, and maintenance may
	// rewrite parts of the general record.
	if err := settings.Write(s.GameDir, e.Settings); err != nil {
		return nil, err
	}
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
	status(savingStatus)
	return snapshot.Pack(s.GameDir, base)
}

// CalendarYear is the year new games are set in: 1992, when 1.03d
// came out (archives/README.md), is more fun than the host's year, and
// 1.03d's two-digit stardates ("12/14/04": the year less 1988) read as
// they did then. Games made before it stay on the host's year: moving a game
// already played into the past would put its own dates in the future.
const CalendarYear = 1992

const savingStatus = "Saving the universe..."

// BangSteps is how many steps BangStep counts, ready being the last.
const BangSteps = 6

// BangStep places a universe's Big Bang on a progress bar, from its
// status and the latest status message Bang (or the game's setup it
// runs) gave: 0 while it waits its turn, BangSteps when it's ready.
// The messages come in this order; a later one never maps lower.
func BangStep(status, detail string) int {
	switch status {
	case StatusNew:
		return 0
	case StatusReady:
		return BangSteps
	case StatusBanging:
	default:
		return 0
	}
	switch {
	case detail == savingStatus:
		return 5
	case strings.HasPrefix(detail, "Running daily maintenance"),
		// The add-ons install and first run after the maintenance.
		strings.HasPrefix(detail, "Installing ") && !strings.HasPrefix(detail, "Installing TradeWars"),
		strings.HasPrefix(detail, "Running "):
		return 4
	case strings.HasPrefix(detail, "Setting up"):
		return 3
	case strings.HasPrefix(detail, "Installing TradeWars"):
		return 2
	}
	return 1
}
