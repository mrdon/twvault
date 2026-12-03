package snapshot

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mrdon/twvault/twmp/internal/blob"
)

// writeTree makes files (name -> content; a name ending in "/" is a
// directory) under dir.
func writeTree(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for n, c := range files {
		p := filepath.Join(dir, filepath.FromSlash(strings.TrimSuffix(n, "/")))
		if strings.HasSuffix(n, "/") {
			if err := os.MkdirAll(p, 0o755); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// sameTree fails t unless a and b hold the same files and directories,
// byte for byte (leaving out lock files, as snapshots do).
func sameTree(t *testing.T, a, b string) {
	t.Helper()
	ta, err := walk(a)
	if err != nil {
		t.Fatal(err)
	}
	tb, err := walk(b)
	if err != nil {
		t.Fatal(err)
	}
	for n, x := range ta {
		y, ok := tb[n]
		switch {
		case !ok:
			t.Errorf("%s: missing after restore", n)
		case x.dir != y.dir:
			t.Errorf("%s: directory %v, want %v", n, y.dir, x.dir)
		case !x.dir:
			if same, err := sameFile(filepath.Join(a, n), filepath.Join(b, n)); err != nil || !same {
				t.Errorf("%s: differs after restore (%v)", n, err)
			}
			if ma, mb := modTime(t, filepath.Join(a, n)), modTime(t, filepath.Join(b, n)); !sameTime(ma, mb) {
				t.Errorf("%s: dated %v after restore, want %v", n, mb, ma)
			}
		}
	}
	for n := range tb {
		if _, ok := ta[n]; !ok {
			t.Errorf("%s: extra after restore", n)
		}
	}
}

func modTime(t *testing.T, p string) time.Time {
	t.Helper()
	fi, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	return fi.ModTime()
}

// setDate dates the file name under dir.
func setDate(t *testing.T, dir, name string, when time.Time) {
	t.Helper()
	if err := os.Chtimes(filepath.Join(dir, filepath.FromSlash(name)), when, when); err != nil {
		t.Fatal(err)
	}
}

func newBases(t *testing.T) (*Bases, blob.Store) {
	store := blob.FS{Dir: t.TempDir()}
	return &Bases{Dir: t.TempDir(), Blobs: store}, store
}

var pristine = map[string]string{
	"TW2002.EXE":    strings.Repeat("program ", 1000),
	"TWOPENG.DAT":   "opening",
	"GONE.DAT":      "the game deletes this",
	"OLD/":          "",
	"OLD/X.DAT":     "in a directory the game removes",
	"FLIP":          "a file that becomes a directory",
	"EMPTY/":        "",
	".tw-installed": fixedInstalled,
}

func TestRoundTrip(t *testing.T) {
	ctx := context.Background()
	bases, store := newBases(t)
	src := t.TempDir()
	writeTree(t, src, pristine)
	base, err := bases.FromDir(ctx, "1.03d", src)
	if err != nil {
		t.Fatal(err)
	}

	game := t.TempDir()
	if err := base.CopyTo(game); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"GONE.DAT", "OLD", "FLIP"} {
		if err := os.RemoveAll(filepath.Join(game, n)); err != nil {
			t.Fatal(err)
		}
	}
	writeTree(t, game, map[string]string{
		"TWOPENG.DAT": "changed",
		"TWDATA.DAT":  "new",
		"NOTHING.DAT": "",
		"FLIP/":       "",
		"NEW/SUB/":    "",
		"NEW/A.DAT":   "a",
		".tw-lock-1":  "left out",
	})
	// DOS programs see file dates, so they survive a restore: those of
	// changed and new files, and a date the game changed on a file it
	// left alone (TW2002.EXE).
	setDate(t, game, "TWOPENG.DAT", time.Date(2038, 12, 3, 1, 54, 18, 0, time.UTC))
	setDate(t, game, "NEW/A.DAT", time.Date(1993, 6, 1, 12, 0, 0, 0, time.UTC))
	setDate(t, game, "TW2002.EXE", time.Date(1994, 2, 3, 4, 5, 6, 0, time.UTC))
	data, err := Pack(game, base)
	if err != nil {
		t.Fatal(err)
	}
	zr, _ := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	var names []string
	for _, f := range zr.File {
		names = append(names, f.Name)
	}
	if got, want := strings.Join(names, " "), ManifestName+" FLIP/ NEW/ NEW/A.DAT NEW/SUB/ NOTHING.DAT TW2002.EXE TWDATA.DAT TWOPENG.DAT"; got != want {
		t.Errorf("snapshot holds %s\nwant %s", got, want)
	}

	// On another machine: an empty cache, the same blob store.
	other := &Bases{Dir: t.TempDir(), Blobs: store}
	out := filepath.Join(t.TempDir(), "restored")
	if err := Restore(ctx, other, data, out); err != nil {
		t.Fatal(err)
	}
	os.Remove(filepath.Join(game, ".tw-lock-1"))
	sameTree(t, game, out)

	if err := Restore(ctx, other, data, out); err == nil {
		t.Error("restored over a game directory")
	}
}

// A base installed twice is one base: the install time doesn't count.
func TestEnsureShared(t *testing.T) {
	if testing.Short() {
		t.Skip("installs 1.03d")
	}
	ctx := context.Background()
	bases, store := newBases(t)
	a, err := bases.Ensure(ctx, "1.03d")
	if err != nil {
		t.Fatal(err)
	}
	again, err := bases.Ensure(ctx, "1.03d")
	if err != nil || again != a {
		t.Fatalf("second Ensure %+v, %v; first %+v", again, err, a)
	}
	b, err := (&Bases{Dir: t.TempDir(), Blobs: store}).Ensure(ctx, "1.03d")
	if err != nil {
		t.Fatal(err)
	}
	if b.Digest != a.Digest {
		t.Errorf("reinstalling gave base %s, then %s", a.Digest, b.Digest)
	}
	keys, _ := store.List(ctx, "bases/")
	if len(keys) != 1 {
		t.Errorf("bases stored: %v", keys)
	}
}

// Universes stored before snapshots were whole-directory zips.
func TestRestoreWholeZip(t *testing.T) {
	src := t.TempDir()
	writeTree(t, src, pristine)
	data, err := zipFiles(src, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	bases, _ := newBases(t)
	out := t.TempDir()
	if err := Restore(context.Background(), bases, data, out); err != nil {
		t.Fatal(err)
	}
	sameTree(t, src, out)
}

func TestRestoreMissingBase(t *testing.T) {
	bases, _ := newBases(t)
	src := t.TempDir()
	writeTree(t, src, map[string]string{"A": "a"})
	data, err := Pack(src, Base{Version: "1.03d", Digest: "0000", Dir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	err = Restore(context.Background(), bases, data, t.TempDir())
	if !errors.Is(err, blob.ErrNotFound) {
		t.Errorf("restore without its base: %v", err)
	}
}

func TestRestoreRefusesEscape(t *testing.T) {
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	w, _ := zw.Create("../evil")
	w.Write([]byte("x"))
	zw.Close()
	bases, _ := newBases(t)
	if err := Restore(context.Background(), bases, b.Bytes(), t.TempDir()); err == nil {
		t.Error("unpacked ../evil")
	}
}
