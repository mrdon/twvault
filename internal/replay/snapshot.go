package replay

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// zipEpoch is every snapshot entry's time, so a snapshot's bytes depend
// only on the files. The program's view of file times is journaled.
var zipEpoch = time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC)

// Snapshot zips the directory tree at dir and returns the zip and its
// TreeHash.
func Snapshot(dir string) ([]byte, string, error) {
	files, err := tree(dir)
	if err != nil {
		return nil, "", err
	}
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for _, f := range files {
		method := zip.Deflate
		if f.dir {
			method = zip.Store
		}
		w, err := zw.CreateHeader(&zip.FileHeader{Name: f.name, Method: method, Modified: zipEpoch})
		if err != nil {
			return nil, "", err
		}
		if _, err := w.Write(f.data); err != nil {
			return nil, "", err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, "", err
	}
	return b.Bytes(), treeHash(files), nil
}

// TreeHash identifies a directory tree's contents (names and bytes, not
// times): the SHA-256 of a line per entry in name order, "name\x00" and
// the file's SHA-256 in hex, or "name/" for a directory.
func TreeHash(dir string) (string, error) {
	files, err := tree(dir)
	if err != nil {
		return "", err
	}
	return treeHash(files), nil
}

type entry struct {
	name string // '/'-separated; directories end in '/'
	dir  bool
	data []byte
}

func tree(dir string) ([]entry, error) {
	var out []entry
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || p == dir {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		switch {
		case d.IsDir():
			out = append(out, entry{name: rel + "/", dir: true})
		case d.Type().IsRegular():
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			out = append(out, entry{name: rel, data: b})
		}
		return nil
	})
	sort.Slice(out, func(i, j int) bool { return out[i].name < out[j].name })
	return out, err
}

func treeHash(files []entry) string {
	h := sha256.New()
	for _, f := range files {
		if f.dir {
			fmt.Fprintf(h, "%s\n", f.name)
			continue
		}
		sum := sha256.Sum256(f.data)
		fmt.Fprintf(h, "%s\x00%x\n", f.name, sum)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// restore unpacks a snapshot into dir (which should be empty) and checks
// the result hashes to want.
func restore(snap []byte, dir, want string) error {
	zr, err := zip.NewReader(bytes.NewReader(snap), int64(len(snap)))
	if err != nil {
		return fmt.Errorf("snapshot: %w", err)
	}
	for _, f := range zr.File {
		name := path.Clean(f.Name)
		if path.IsAbs(name) || name == ".." || strings.HasPrefix(name, "../") {
			return fmt.Errorf("snapshot: bad name %q", f.Name)
		}
		dst := filepath.Join(dir, filepath.FromSlash(name))
		if strings.HasSuffix(f.Name, "/") {
			if err := os.MkdirAll(dst, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		if err := extract(f, dst); err != nil {
			return err
		}
	}
	got, err := TreeHash(dir)
	if err != nil {
		return err
	}
	if got != want {
		return fmt.Errorf("snapshot: restored directory hashes to %s, recorded %s", got, want)
	}
	return nil
}

func extract(f *zip.File, dst string) error {
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, rc); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
