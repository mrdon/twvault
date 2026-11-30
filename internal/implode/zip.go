package implode

import (
	"archive/zip"
	"errors"
	"fmt"
	"hash"
	"hash/crc32"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// ErrChecksum is returned when decompressed data fails the CRC-32 check.
var ErrChecksum = errors.New("implode: checksum error")

type entryInfo struct {
	method uint16
	flags  uint16
	size   int64
}

// Register installs decompressors for methods 1 and 6 on z so that
// f.Open works for those entries (archive/zip then also verifies CRC-32).
//
// archive/zip's Decompressor receives only the compressed stream, not the
// entry's flags or size, so Register indexes z.File by data offset and
// recovers the entry from the *io.SectionReader that archive/zip passes in.
func Register(z *zip.Reader) {
	byOffset := make(map[int64]entryInfo)
	for _, f := range z.File {
		if f.Method != MethodImplode && f.Method != MethodShrink {
			continue
		}
		off, err := f.DataOffset()
		if err != nil {
			continue
		}
		byOffset[off] = entryInfo{f.Method, f.Flags, int64(f.UncompressedSize64)}
	}
	for _, m := range []uint16{MethodShrink, MethodImplode} {
		z.RegisterDecompressor(m, func(r io.Reader) io.ReadCloser {
			sr, ok := r.(*io.SectionReader)
			if !ok {
				return errReader{errors.New("implode: unexpected decompressor input")}
			}
			_, off, _ := sr.Outer()
			e, ok := byOffset[off]
			if !ok || e.method != m {
				return errReader{errors.New("implode: unknown zip entry")}
			}
			return newDecompressor(r, e)
		})
	}
}

func newDecompressor(r io.Reader, e entryInfo) io.ReadCloser {
	if e.method == MethodShrink {
		return NewShrinkReader(r, e.size)
	}
	return NewReader(r, e.flags, e.size)
}

type errReader struct{ err error }

func (e errReader) Read([]byte) (int, error) { return 0, e.err }
func (e errReader) Close() error             { return nil }

// Open opens f for reading. Methods 1 (Shrink) and 6 (Implode) are decoded
// by this package from the raw data, with CRC-32 and size verification;
// all other methods fall back to f.Open.
func Open(f *zip.File) (io.ReadCloser, error) {
	if f.Method != MethodImplode && f.Method != MethodShrink {
		return f.Open()
	}
	raw, err := f.OpenRaw()
	if err != nil {
		return nil, err
	}
	e := entryInfo{f.Method, f.Flags, int64(f.UncompressedSize64)}
	return &checksumReader{
		rc:   newDecompressor(raw, e),
		hash: crc32.NewIEEE(),
		want: f.CRC32,
		size: e.size,
	}, nil
}

type checksumReader struct {
	rc   io.ReadCloser
	hash hash.Hash32
	want uint32
	size int64
	n    int64
	err  error
}

func (c *checksumReader) Read(p []byte) (int, error) {
	if c.err != nil {
		return 0, c.err
	}
	n, err := c.rc.Read(p)
	c.hash.Write(p[:n])
	c.n += int64(n)
	if err == io.EOF {
		switch {
		case c.n != c.size:
			err = io.ErrUnexpectedEOF
		case c.hash.Sum32() != c.want:
			err = fmt.Errorf("%w: got %08x, want %08x", ErrChecksum, c.hash.Sum32(), c.want)
		}
	}
	if err != nil {
		c.err = err
	}
	return n, err
}

func (c *checksumReader) Close() error { return c.rc.Close() }

// safePath validates an archive entry name and returns its path under dst.
func safePath(dst, name string) (string, error) {
	name = strings.ReplaceAll(name, `\`, "/")
	if name == "" || strings.HasPrefix(name, "/") || filepath.VolumeName(name) != "" {
		return "", fmt.Errorf("implode: unsafe path %q", name)
	}
	for _, part := range strings.Split(name, "/") {
		if part == ".." {
			return "", fmt.Errorf("implode: unsafe path %q", name)
		}
	}
	rel := filepath.FromSlash(strings.TrimSuffix(name, "/"))
	if !filepath.IsLocal(rel) {
		return "", fmt.Errorf("implode: unsafe path %q", name)
	}
	return filepath.Join(dst, rel), nil
}

// ExtractAll writes every regular file in z under dst using Open. Names are
// kept as stored (no case folding); absolute paths and ".." components are
// rejected. File modification times are preserved.
func ExtractAll(z *zip.Reader, dst string) error {
	for _, f := range z.File {
		path, err := safePath(dst, f.Name)
		if err != nil {
			return err
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(path, 0o755); err != nil {
				return err
			}
			continue
		}
		if !f.Mode().IsRegular() {
			continue
		}
		if err := extractFile(f, path); err != nil {
			return fmt.Errorf("implode: extract %s: %w", f.Name, err)
		}
	}
	return nil
}

func extractFile(f *zip.File, path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	rc, err := Open(f)
	if err != nil {
		return err
	}
	defer rc.Close()
	out, err := os.Create(path)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, rc); err != nil {
		out.Close()
		os.Remove(path)
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	if !f.Modified.IsZero() {
		return os.Chtimes(path, f.Modified, f.Modified)
	}
	return nil
}
