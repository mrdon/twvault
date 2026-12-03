package blob

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestFSWriteOnce(t *testing.T) {
	ctx := context.Background()
	s := FS{Dir: filepath.Join(t.TempDir(), "blobs")}
	if keys, err := s.List(ctx, ""); err != nil || len(keys) != 0 {
		t.Fatalf("empty store: %v %v", keys, err)
	}
	if err := s.Put(ctx, "universes/a/initial.zip", strings.NewReader("one")); err != nil {
		t.Fatal(err)
	}
	if err := s.Put(ctx, "universes/a/initial.zip", strings.NewReader("two")); !errors.Is(err, ErrExists) {
		t.Fatalf("overwrite: %v", err)
	}
	if err := s.Put(ctx, "universes/b/initial.zip", strings.NewReader("b")); err != nil {
		t.Fatal(err)
	}
	r, err := s.Get(ctx, "universes/a/initial.zip")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(r)
	r.Close()
	if string(b) != "one" {
		t.Errorf("got %q", b)
	}
	if _, err := s.Get(ctx, "universes/c/initial.zip"); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing: %v", err)
	}
	keys, err := s.List(ctx, "universes/a/")
	if err != nil || !slices.Equal(keys, []string{"universes/a/initial.zip"}) {
		t.Errorf("list = %v %v", keys, err)
	}
}

func TestBadKeys(t *testing.T) {
	s := FS{Dir: t.TempDir()}
	for _, k := range []string{"", "../x", "a/../b", "/abs", "a//b", ".hidden", "a/.b", `a\b`} {
		if err := s.Put(context.Background(), k, strings.NewReader("x")); err == nil {
			t.Errorf("key %q accepted", k)
		}
	}
}

func TestFSDelete(t *testing.T) {
	ctx := context.Background()
	dir := filepath.Join(t.TempDir(), "blobs")
	s := FS{Dir: dir}
	if err := s.Put(ctx, "universes/a/initial.zip", strings.NewReader("one")); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(ctx, "universes/a/initial.zip"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(ctx, "universes/a/initial.zip"); !errors.Is(err, ErrNotFound) {
		t.Errorf("still there: %v", err)
	}
	if err := s.Delete(ctx, "universes/a/initial.zip"); err != nil {
		t.Errorf("deleting twice: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "universes")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("empty directories left behind: %v", err)
	}
	if _, err := os.Stat(dir); err != nil {
		t.Errorf("store root removed: %v", err)
	}
	if err := s.Delete(ctx, "../escape"); err == nil {
		t.Error("bad key accepted")
	}
}
