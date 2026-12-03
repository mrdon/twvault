// Package snapshot packs a game directory into a blob and restores it.
//
// Almost all of a game directory is the version's own programs, art and
// docs, the same in every universe. A snapshot holds only the files that
// differ from that pristine install (its base), so a universe costs tens
// of kilobytes rather than half a megabyte. A snapshot is a zip:
//
//   - "twmp-state.json", the manifest: the version, the base's digest,
//     and the base's files and directories the game has deleted;
//   - every file (and directory) that is new or differs from the base,
//     in content or in date.
//
// Restoring copies the base, removes what was deleted and unpacks the
// rest, which gives back the zipped directory byte for byte, with each
// file's date to the second. DOS programs can see file dates, so a game
// must find them as it left them. A zip with
// no manifest is a whole game directory (how universes were first
// stored) and is simply unpacked.
package snapshot

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// ManifestName names the manifest entry. It can't clash with a game's
// file: DOS names are 8.3, and twvault's own markers start with ".tw-".
const ManifestName = "twmp-state.json"

type manifest struct {
	Format  int      `json:"format"`
	Version string   `json:"version"`
	Base    string   `json:"base"`
	Deleted []string `json:"deleted,omitempty"`
}

// zipEpoch dates the manifest and directories, so the zip depends only
// on the files and their dates.
var zipEpoch = time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC)

// Pack zips what differs in dir from base.
func Pack(dir string, base Base) ([]byte, error) {
	have, err := walk(dir)
	if err != nil {
		return nil, err
	}
	if _, ok := have[ManifestName]; ok {
		return nil, fmt.Errorf("snapshot: the game has a file named %s", ManifestName)
	}
	was, err := walk(base.Dir)
	if err != nil {
		return nil, err
	}
	m := &manifest{Format: 1, Version: base.Version, Base: base.Digest}
	for n, w := range was {
		if h, ok := have[n]; !ok || h.dir != w.dir {
			m.Deleted = append(m.Deleted, n)
		}
	}
	sort.Strings(m.Deleted)
	var changed []string
	for n, h := range have {
		w, ok := was[n]
		if ok && w.dir == h.dir {
			if h.dir {
				continue
			}
			same, err := sameFile(filepath.Join(dir, n), filepath.Join(base.Dir, n))
			if err != nil {
				return nil, err
			}
			if same {
				same, err = sameDate(filepath.Join(dir, n), filepath.Join(base.Dir, n))
				if err != nil {
					return nil, err
				}
			}
			if same {
				continue
			}
		}
		changed = append(changed, n)
	}
	return zipFiles(dir, changed, m)
}

// Restore unpacks a snapshot (or a whole-directory zip) into dst, which
// must be empty or not exist yet. bases supplies the snapshot's base.
func Restore(ctx context.Context, bases *Bases, data []byte, dst string) error {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return err
	}
	if ents, err := os.ReadDir(dst); err == nil && len(ents) > 0 {
		return fmt.Errorf("snapshot: %s is not empty", dst)
	}
	m, err := readManifest(zr)
	if err != nil {
		return err
	}
	if m != nil {
		if m.Format != 1 {
			return fmt.Errorf("snapshot: unknown format %d", m.Format)
		}
		base, err := bases.get(ctx, m.Version, m.Base)
		if err != nil {
			return err
		}
		if err := base.CopyTo(dst); err != nil {
			return err
		}
		for _, n := range m.Deleted {
			p, err := local(dst, n)
			if err != nil {
				return err
			}
			if err := os.RemoveAll(p); err != nil {
				return err
			}
		}
	}
	return unzip(zr, dst)
}

func readManifest(zr *zip.Reader) (*manifest, error) {
	for _, f := range zr.File {
		if f.Name != ManifestName {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		defer rc.Close()
		var m manifest
		if err := json.NewDecoder(rc).Decode(&m); err != nil {
			return nil, fmt.Errorf("snapshot manifest: %w", err)
		}
		return &m, nil
	}
	return nil, nil
}

// node is one entry of a directory tree, by '/'-separated relative name.
type node struct{ dir bool }

// walk lists the files and directories under dir. It leaves out the
// lock files twvault keeps while a program runs: they belong to that
// run, not to the game.
func walk(dir string) (map[string]node, error) {
	out := map[string]node{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || p == dir {
			return err
		}
		if strings.HasPrefix(d.Name(), ".tw-lock") {
			return nil
		}
		if !d.IsDir() && !d.Type().IsRegular() {
			return fmt.Errorf("snapshot: %s is not a regular file", p)
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		out[filepath.ToSlash(rel)] = node{dir: d.IsDir()}
		return nil
	})
	return out, err
}

func sameFile(a, b string) (bool, error) {
	x, err := os.ReadFile(a)
	if err != nil {
		return false, err
	}
	y, err := os.ReadFile(b)
	if err != nil {
		return false, err
	}
	return bytes.Equal(x, y), nil
}

// sameDate reports whether files a and b have the same date, to the
// second, which is as fine as a zip keeps it (and finer than DOS's two).
func sameDate(a, b string) (bool, error) {
	x, err := os.Stat(a)
	if err != nil {
		return false, err
	}
	y, err := os.Stat(b)
	if err != nil {
		return false, err
	}
	return sameTime(x.ModTime(), y.ModTime()), nil
}

func sameTime(a, b time.Time) bool { return a.Unix() == b.Unix() }

// zipFiles zips the named entries of dir (all of them if names is nil),
// after the manifest m if there is one. Deflate at its best level: the
// state is mostly TWDATA.DAT, which it packs about 5% smaller than the
// default for no noticeable time.
func zipFiles(dir string, names []string, m *manifest) ([]byte, error) {
	if names == nil {
		tree, err := walk(dir)
		if err != nil {
			return nil, err
		}
		for n := range tree {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	zw.RegisterCompressor(zip.Deflate, func(w io.Writer) (io.WriteCloser, error) {
		return flate.NewWriter(w, flate.BestCompression)
	})
	if m != nil {
		js, err := json.Marshal(m)
		if err != nil {
			return nil, err
		}
		w, err := zw.CreateHeader(&zip.FileHeader{Name: ManifestName, Method: zip.Deflate, Modified: zipEpoch})
		if err != nil {
			return nil, err
		}
		if _, err := w.Write(js); err != nil {
			return nil, err
		}
	}
	for _, n := range names {
		p := filepath.Join(dir, filepath.FromSlash(n))
		fi, err := os.Stat(p)
		if err != nil {
			return nil, err
		}
		if fi.IsDir() {
			if _, err := zw.CreateHeader(&zip.FileHeader{Name: n + "/", Modified: zipEpoch}); err != nil {
				return nil, err
			}
			continue
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		w, err := zw.CreateHeader(&zip.FileHeader{Name: n, Method: zip.Deflate, Modified: fi.ModTime().UTC()})
		if err != nil {
			return nil, err
		}
		if _, err := w.Write(data); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// unzip writes the zip's entries (but not a manifest) under dst.
func unzip(zr *zip.Reader, dst string) error {
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	for _, f := range zr.File {
		if f.Name == ManifestName {
			continue
		}
		p, err := local(dst, strings.TrimSuffix(f.Name, "/"))
		if err != nil {
			return err
		}
		if strings.HasSuffix(f.Name, "/") {
			if err := os.MkdirAll(p, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		data, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			return fmt.Errorf("%s: %w", f.Name, err)
		}
		if err := os.WriteFile(p, data, 0o644); err != nil {
			return err
		}
		if err := os.Chtimes(p, f.Modified, f.Modified); err != nil {
			return err
		}
	}
	return nil
}

// local turns a '/'-separated name from a blob into a path under dst,
// refusing any that would land outside it.
func local(dst, name string) (string, error) {
	rel := filepath.FromSlash(name)
	if name == "" || !filepath.IsLocal(rel) {
		return "", errors.New("snapshot: bad name " + name)
	}
	return filepath.Join(dst, rel), nil
}
