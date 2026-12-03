// Package blob stores twmp's durable game files: write-once blobs keyed
// by universe (and later session), e.g. "universes/<id>/initial.zip",
// plus the pristine installs universes are snapshots of ("bases/...").
// A blob is never changed after it is written; a new state is a new
// key. Blobs are only removed when the game they belong to is deleted. The filesystem store comes first; an object store (DigitalOcean
// Spaces) can implement the same interface later.
package blob

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Store puts, gets and lists blobs by key.
type Store interface {
	// Put writes a new blob. It fails with ErrExists if the key is taken.
	Put(ctx context.Context, key string, r io.Reader) error
	// Get opens a blob; it fails with ErrNotFound if there is none.
	Get(ctx context.Context, key string) (io.ReadCloser, error)
	// List returns the keys starting with prefix, sorted.
	List(ctx context.Context, prefix string) ([]string, error)
	// Delete removes a blob. Deleting one that isn't there is not an
	// error, so an interrupted cleanup can simply run again.
	Delete(ctx context.Context, key string) error
}

var (
	ErrExists   = errors.New("blob already exists")
	ErrNotFound = errors.New("blob not found")
)

// keyRE keeps keys portable to object stores and safe as file paths:
// '/'-separated segments of letters, digits, '.', '_' and '-', none
// starting with '.'.
var keyRE = regexp.MustCompile(`^[A-Za-z0-9_-][A-Za-z0-9._-]*(/[A-Za-z0-9_-][A-Za-z0-9._-]*)*$`)

// ValidKey reports whether key may name a blob.
func ValidKey(key string) bool { return keyRE.MatchString(key) }

// FS keeps blobs as files under Dir.
type FS struct{ Dir string }

func (s FS) path(key string) (string, error) {
	if !ValidKey(key) {
		return "", fmt.Errorf("blob: bad key %q", key)
	}
	return filepath.Join(s.Dir, filepath.FromSlash(key)), nil
}

// Put writes to a temporary file and links it into place, so a reader
// never sees half a blob and an existing one is never replaced.
func (s FS) Put(_ context.Context, key string, r io.Reader) error {
	p, err := s.path(key)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(p), ".put-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := io.Copy(tmp, r); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil {
		return err
	}
	if err := os.Link(tmp.Name(), p); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return fmt.Errorf("%w: %s", ErrExists, key)
		}
		return err
	}
	return nil
}

func (s FS) Get(_ context.Context, key string) (io.ReadCloser, error) {
	p, err := s.path(key)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(p)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%w: %s", ErrNotFound, key)
	}
	return f, err
}

func (s FS) List(_ context.Context, prefix string) ([]string, error) {
	var out []string
	err := filepath.WalkDir(s.Dir, func(p string, d fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) && p == s.Dir {
			return filepath.SkipDir
		}
		if err != nil || d.IsDir() || strings.HasPrefix(d.Name(), ".") {
			return err
		}
		rel, err := filepath.Rel(s.Dir, p)
		if err != nil {
			return err
		}
		if key := filepath.ToSlash(rel); strings.HasPrefix(key, prefix) {
			out = append(out, key)
		}
		return nil
	})
	sort.Strings(out)
	return out, err
}

func (s FS) Delete(_ context.Context, key string) error {
	p, err := s.path(key)
	if err != nil {
		return err
	}
	if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	// Drop directories the blob leaves empty, up to the store's root.
	for dir := filepath.Dir(p); dir != filepath.Clean(s.Dir); dir = filepath.Dir(dir) {
		if os.Remove(dir) != nil {
			break
		}
	}
	return nil
}
