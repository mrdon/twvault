package snapshot

import (
	"context"
	"errors"
	"io/fs"
	"testing"
)

// A file the game changed is read straight from the snapshot; one it
// left as installed is not in it.
func TestReadFile(t *testing.T) {
	bases, _ := newBases(t)
	src := t.TempDir()
	writeTree(t, src, pristine)
	base, err := bases.FromDir(context.Background(), "1.03d", src)
	if err != nil {
		t.Fatal(err)
	}
	game := t.TempDir()
	if err := base.CopyTo(game); err != nil {
		t.Fatal(err)
	}
	writeTree(t, game, map[string]string{"TWDATA.DAT": "universe"})
	data, err := Pack(game, base)
	if err != nil {
		t.Fatal(err)
	}
	if b, err := ReadFile(data, "TWDATA.DAT"); err != nil || string(b) != "universe" {
		t.Errorf("TWDATA.DAT = %q, %v", b, err)
	}
	if _, err := ReadFile(data, "GALABANK.DAT"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a file not in it: %v", err)
	}
}
