package game

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/mrdon/twvault/archives"
	"github.com/mrdon/twvault/internal/implode"
	"github.com/mrdon/twvault/internal/lha"
	"github.com/mrdon/twvault/internal/log"
)

// Dirs holds the host locations tw uses.
type Dirs struct {
	Data string // per-version installs, e.g. Data/1.03d
}

// DefaultDirs follows the XDG base directory conventions.
func DefaultDirs() (Dirs, error) {
	data := os.Getenv("XDG_DATA_HOME")
	if data == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return Dirs{}, err
		}
		data = filepath.Join(home, ".local", "share")
	}
	return Dirs{Data: filepath.Join(data, "tw")}, nil
}

// GameDir is where a version's files live; it is the emulated C: drive.
func (d Dirs) GameDir(v Version) string { return filepath.Join(d.Data, v.ID) }

const installedMarker = ".tw-installed"

// Installed reports whether the version's files are already unpacked.
func (d Dirs) Installed(v Version) bool {
	_, err := os.Stat(filepath.Join(d.GameDir(v), installedMarker))
	return err == nil
}

// Install unpacks the version's embedded archives into its game directory.
// status receives short progress messages.
func (d Dirs) Install(v Version, status func(string)) error {
	dir := d.GameDir(v)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for _, a := range v.Archives {
		if len(a.Files) > 0 {
			if err := copyLoose(a, filepath.Join(dir, a.Dir)); err != nil {
				return err
			}
			continue
		}
		data, err := archiveData(a)
		if err != nil {
			return err
		}
		status("Unpacking " + path.Base(a.File))
		sub := filepath.Join(dir, a.Dir)
		log.Info("unpacking archive", "file", a.File, "dir", sub)
		if err := os.MkdirAll(sub, 0o755); err != nil {
			return err
		}
		if err := extract(data, sub); err != nil {
			return fmt.Errorf("extract %s: %w", path.Base(a.File), err)
		}
		for _, n := range a.Nested {
			np := filepath.Join(sub, n)
			nested, err := os.ReadFile(np)
			if err != nil {
				return fmt.Errorf("nested archive %s: %w", n, err)
			}
			dst := sub
			if into, ok := a.Into[n]; ok {
				dst = filepath.Join(dir, filepath.FromSlash(into))
				if err := os.MkdirAll(dst, 0o755); err != nil {
					return err
				}
			}
			if err := extract(nested, dst); err != nil {
				return fmt.Errorf("extract %s: %w", n, err)
			}
			os.Remove(np)
		}
		if err := runSFX(dir, a, status); err != nil {
			return err
		}
		if err := copyUp(dir, a); err != nil {
			return err
		}
	}
	if v.Configure != nil {
		status("Configuring " + v.Title())
		if err := v.Configure(dir); err != nil {
			return fmt.Errorf("configure %s: %w", v.ID, err)
		}
	}
	return os.WriteFile(filepath.Join(dir, installedMarker), []byte(time.Now().Format(time.RFC3339)+"\n"), 0o644)
}

// copyLoose copies an Archive's loose files (no archive file: File is a
// directory of archives.FS) into dst.
func copyLoose(a Archive, dst string) error {
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	for _, pat := range a.Files {
		names, err := fs.Glob(archives.FS, path.Join(a.File, pat))
		if err != nil || len(names) == 0 {
			return fmt.Errorf("embedded files %s/%s: none found", a.File, pat)
		}
		for _, n := range names {
			b, err := archives.FS.ReadFile(n)
			if err != nil {
				return err
			}
			log.Info("installing file", "file", n, "dir", dst)
			if err := os.WriteFile(filepath.Join(dst, path.Base(n)), b, 0o644); err != nil {
				return err
			}
		}
	}
	return nil
}

// archiveData returns an embedded archive after verifying its checksum.
func archiveData(a Archive) ([]byte, error) {
	data, err := archives.FS.ReadFile(a.File)
	if err != nil {
		return nil, fmt.Errorf("embedded archive %s: %w", a.File, err)
	}
	sum := sha256.Sum256(data)
	if got := hex.EncodeToString(sum[:]); !strings.EqualFold(got, a.SHA256) {
		return nil, fmt.Errorf("embedded archive %s: checksum mismatch (got %s)", a.File, got)
	}
	return data, nil
}

// extract unpacks a zip archive (or PKSFX self-extractor), falling back to
// LHA (plain or self-extracting) for archives that aren't zips.
func extract(data []byte, dst string) error {
	r, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		if lha.Is(data) {
			return lha.Extract(data, dst)
		}
		return err
	}
	return implode.ExtractAll(r, dst)
}
