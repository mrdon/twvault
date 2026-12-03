package universes

import (
	"archive/zip"
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mrdon/twvault/internal/game"
	"github.com/mrdon/twvault/internal/tw103d/settings"
)

// Edits are what the creator chose to change from a fresh Big Bang.
type Edits struct {
	Settings settings.Values
	Ships    Ships
}

// BangFunc makes a new universe's files in workDir (a fresh, empty
// directory) with the given edits, and returns them as a zip. Tests
// swap in a fast fake; Bang is the real thing.
type BangFunc func(workDir string, e Edits, status func(string)) ([]byte, error)

// Bang installs TradeWars 2002 v1.03d, runs its first-use setup (BIGBANG,
// then the first EXTERN) on the emulator, applies the settings to
// TWDATA.DAT as TEDIT would and the ship edits, and zips the whole game
// directory. The zip is the universe's initial state: unzip it to get a
// game directory the emulator can run.
//
// The zip holds the game programs too. A universe with renamed ship
// classes holds its own patched copies, so every session, replay and
// fork of it runs exactly those (a recording's dir_sha256 covers them),
// and every other universe keeps the stock programs.
func Bang(workDir string, e Edits, status func(string)) ([]byte, error) {
	v, err := game.Lookup(Version)
	if err != nil {
		return nil, err
	}
	dirs := game.Dirs{Data: workDir}
	if err := dirs.Install(v, status); err != nil {
		return nil, err
	}
	s := &game.Session{Version: v, GameDir: dirs.GameDir(v), Caller: game.Caller{Name: "twmp", Node: 1}}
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
	return zipDir(s.GameDir)
}

// zipEpoch dates every entry, so the zip depends only on the files.
var zipEpoch = time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC)

// zipDir packs dir, leaving out the lock file twvault keeps while a
// program runs (its .tw-installed and maintenance markers are kept, so
// an unpacked copy needs neither install nor today's maintenance).
func zipDir(dir string) ([]byte, error) {
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || p == dir {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		name := filepath.ToSlash(rel)
		if d.IsDir() {
			_, err := zw.CreateHeader(&zip.FileHeader{Name: name + "/", Modified: zipEpoch})
			return err
		}
		if strings.HasPrefix(d.Name(), ".tw-lock") {
			return nil
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		w, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: zipEpoch})
		if err != nil {
			return err
		}
		_, err = w.Write(data)
		return err
	})
	if err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}
