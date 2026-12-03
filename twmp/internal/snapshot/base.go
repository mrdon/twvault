package snapshot

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/mrdon/twvault/internal/game"
	"github.com/mrdon/twvault/twmp/internal/blob"
)

// A Base is a pristine install of a game version: the files every
// universe of that version starts from. Snapshots hold only what differs
// from their base, and name it by Digest, a hash of its files.
type Base struct {
	Version string
	Digest  string
	Dir     string // read-only: copy it, never run a game in it
}

// Bases keeps pristine installs, one per digest, unpacked under Dir (a
// cache: delete it whenever twmp is stopped) and as write-once blobs
// ("bases/<digest>.zip"), so a snapshot can be restored on a machine
// whose twvault would install the version differently, or not at all.
type Bases struct {
	Dir   string
	Blobs blob.Store
}

// BaseKey is the blob key of the base with the given digest. Bases sit
// outside "universes/", so deleting games never deletes them.
func BaseKey(digest string) string { return "bases/" + digest + ".zip" }

// installedMarker is twvault's "installed" marker. Install writes the
// time into it; a base sets a fixed one so that installing the same
// version twice gives the same digest, and thus one shared base.
const (
	installedMarker = ".tw-installed"
	fixedInstalled  = "1980-01-01T00:00:00Z\n"
)

// Ensure returns the base for version, installing it (and storing its
// blob) the first time.
func (b *Bases) Ensure(ctx context.Context, version string) (Base, error) {
	return b.ensure(ctx, version, func(dirs game.Dirs) (string, error) {
		v, err := game.Lookup(version)
		if err != nil {
			return "", err
		}
		return dirs.GameDir(v), dirs.Install(v, func(string) {})
	})
}

// HelperBase names a helper's base, apart from game versions.
func HelperBase(helperID string) string { return "helper-" + helperID }

// EnsureHelper returns the base for twvault's helper helperID: its
// files as installed and set up, which a player's helper files are
// snapshots of. The first time, it runs the helper's setup.
func (b *Bases) EnsureHelper(ctx context.Context, helperID string) (Base, error) {
	return b.ensure(ctx, HelperBase(helperID), func(dirs game.Dirs) (string, error) {
		h, err := game.LookupHelper(helperID)
		if err != nil {
			return "", err
		}
		return dirs.HelperDir(h), dirs.InstallHelper(h, func(string) {}, nil)
	})
}

// ensure returns the base named name, installing it into a scratch data
// directory with install the first time.
func (b *Bases) ensure(ctx context.Context, name string, install func(game.Dirs) (string, error)) (Base, error) {
	ptr := filepath.Join(b.Dir, name+".base")
	if d, err := os.ReadFile(ptr); err == nil {
		digest := strings.TrimSpace(string(d))
		if dirExists(b.dir(digest)) {
			return Base{Version: name, Digest: digest, Dir: b.dir(digest)}, nil
		}
	}
	tmp, err := b.tempDir()
	if err != nil {
		return Base{}, err
	}
	defer os.RemoveAll(tmp)
	dir, err := install(game.Dirs{Data: tmp})
	if err != nil {
		return Base{}, err
	}
	if err := os.WriteFile(filepath.Join(dir, installedMarker), []byte(fixedInstalled), 0o644); err != nil {
		return Base{}, err
	}
	base, err := b.FromDir(ctx, name, dir)
	if err != nil {
		return Base{}, err
	}
	return base, writeFileAtomic(ptr, []byte(base.Digest+"\n"))
}

// FromDir makes the files in src a base for version: it stores them as
// a blob (if no base with the same files is stored yet) and caches them.
// Ensure uses it after installing; tests use it with made-up files.
func (b *Bases) FromDir(ctx context.Context, version, src string) (Base, error) {
	digest, err := Digest(src)
	if err != nil {
		return Base{}, err
	}
	data, err := zipFiles(src, nil, nil)
	if err != nil {
		return Base{}, err
	}
	if err := b.Blobs.Put(ctx, BaseKey(digest), bytes.NewReader(data)); err != nil && !errors.Is(err, blob.ErrExists) {
		return Base{}, err
	}
	if err := b.cache(digest, data); err != nil {
		return Base{}, err
	}
	return Base{Version: version, Digest: digest, Dir: b.dir(digest)}, nil
}

// get returns the base with digest, from the cache or else from its blob.
func (b *Bases) get(ctx context.Context, version, digest string) (Base, error) {
	if !dirExists(b.dir(digest)) {
		r, err := b.Blobs.Get(ctx, BaseKey(digest))
		if err != nil {
			return Base{}, fmt.Errorf("base %s of %s: %w", digest, version, err)
		}
		data, err := io.ReadAll(r)
		r.Close()
		if err != nil {
			return Base{}, err
		}
		if err := b.cache(digest, data); err != nil {
			return Base{}, err
		}
	}
	return Base{Version: version, Digest: digest, Dir: b.dir(digest)}, nil
}

func (b *Bases) dir(digest string) string { return filepath.Join(b.Dir, digest) }

func (b *Bases) tempDir() (string, error) {
	if err := os.MkdirAll(b.Dir, 0o755); err != nil {
		return "", err
	}
	return os.MkdirTemp(b.Dir, ".tmp-")
}

// cache unpacks a base's zip into the cache, checking its digest. It
// unpacks beside the final place and renames, so a reader never sees a
// half-unpacked base; if another restore got there first, that's fine.
func (b *Bases) cache(digest string, data []byte) error {
	if dirExists(b.dir(digest)) {
		return nil
	}
	tmp, err := b.tempDir()
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return err
	}
	if err := unzip(zr, tmp); err != nil {
		return err
	}
	if got, err := Digest(tmp); err != nil {
		return err
	} else if got != digest {
		return fmt.Errorf("base %s: files hash to %s", digest, got)
	}
	if err := os.Rename(tmp, b.dir(digest)); err != nil && !dirExists(b.dir(digest)) {
		return err
	}
	return nil
}

// Digest hashes the names, kinds and contents of the files under dir
// (leaving out lock files, as snapshots do).
func Digest(dir string) (string, error) {
	tree, err := walk(dir)
	if err != nil {
		return "", err
	}
	names := make([]string, 0, len(tree))
	for n := range tree {
		names = append(names, n)
	}
	sort.Strings(names)
	h := sha256.New()
	for _, n := range names {
		if tree[n].dir {
			fmt.Fprintf(h, "d %s\n", n)
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(n)))
		if err != nil {
			return "", err
		}
		sum := sha256.Sum256(data)
		fmt.Fprintf(h, "f %s %s\n", n, hex.EncodeToString(sum[:]))
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// CopyTo copies the base's files into dst, which must be empty or not
// exist yet.
func (b Base) CopyTo(dst string) error {
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	return filepath.WalkDir(b.Dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || p == b.Dir {
			return err
		}
		rel, err := filepath.Rel(b.Dir, p)
		if err != nil {
			return err
		}
		out := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(out, 0o755)
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if err := os.WriteFile(out, data, 0o644); err != nil {
			return err
		}
		// Keep the base's dates: Pack leaves out files whose content and
		// date match it.
		fi, err := d.Info()
		if err != nil {
			return err
		}
		return os.Chtimes(out, fi.ModTime(), fi.ModTime())
	})
}

func dirExists(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.IsDir()
}

func writeFileAtomic(p string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(p), ".tmp-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), p)
}
