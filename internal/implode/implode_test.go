package implode

import (
	"archive/zip"
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestShannonFanoCodes(t *testing.T) {
	// Lengths {2,2,2,3,3}: assignment runs from the longest code down,
	// so later symbols of equal length get smaller codes.
	lengths := []uint8{2, 2, 2, 3, 3}
	got := shannonFanoCodes(lengths)
	want := []uint16{0xC000, 0x8000, 0x4000, 0x2000, 0x0000}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("code[%d] = %#04x, want %#04x (all: %#04x)", i, got[i], want[i], got)
		}
	}

	tree, err := newSFTree(lengths)
	if err != nil {
		t.Fatal(err)
	}
	// Symbol 3 has MSB-first code 001; LSB-first stream bits are 1,0,0.
	br := newBitReader(bytes.NewReader([]byte{0b100}))
	if sym, err := tree.decode(br); err != nil || sym != 3 {
		t.Fatalf("decode = %d, %v; want 3", sym, err)
	}

	if _, err := newSFTree([]uint8{1, 1, 1}); err == nil {
		t.Fatal("expected error for over-subscribed lengths")
	}
}

func TestSafePath(t *testing.T) {
	for _, bad := range []string{"/etc/passwd", "../x", `a\..\..\x`, "a/../../x", ""} {
		if _, err := safePath("/dst", bad); err == nil {
			t.Errorf("safePath(%q) succeeded", bad)
		}
	}
	if p, err := safePath("/dst", "SUB/FILE.TXT"); err != nil || p != filepath.Join("/dst", "SUB", "FILE.TXT") {
		t.Errorf("safePath = %q, %v", p, err)
	}
}

func testArchives(t *testing.T) []string {
	dir := os.Getenv("IMPLODE_TESTDATA")
	if dir == "" {
		t.Skip("IMPLODE_TESTDATA not set (game installs exercise implode too)")
	}
	var out []string
	for _, rel := range []string{
		"dl/2002V103.ZIP", "dl/2002103D.ZIP",
		"x103/TWPGM.EXE", "x103/TWSUPP.EXE", "x103/TWDATA.EXE",
	} {
		p := filepath.Join(dir, rel)
		if _, err := os.Stat(p); err != nil {
			t.Skipf("test archive not present: %s", p)
		}
		out = append(out, p)
	}
	if _, err := exec.LookPath("unzip"); err != nil {
		t.Skip("unzip not installed; cannot build reference output")
	}
	return out
}

func TestExtractRealArchives(t *testing.T) {
	for _, archive := range testArchives(t) {
		t.Run(filepath.Base(archive), func(t *testing.T) {
			ref := t.TempDir()
			cmd := exec.Command("unzip", "-o", "-q", "-d", ref, archive)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("unzip: %v\n%s", err, out)
			}

			z, err := zip.OpenReader(archive)
			if err != nil {
				t.Fatal(err)
			}
			defer z.Close()

			dst := t.TempDir()
			if err := ExtractAll(&z.Reader, dst); err != nil {
				t.Fatal(err)
			}
			Register(&z.Reader)

			methods := map[uint16]int{}
			for _, f := range z.File {
				methods[f.Method]++
				want, err := os.ReadFile(filepath.Join(ref, f.Name))
				if err != nil {
					t.Fatal(err)
				}
				got, err := os.ReadFile(filepath.Join(dst, f.Name))
				if err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(got, want) {
					t.Errorf("%s (method %d): ExtractAll output differs", f.Name, f.Method)
				}
				st, err := os.Stat(filepath.Join(dst, f.Name))
				if err == nil && !st.ModTime().Equal(f.Modified) {
					t.Errorf("%s: mtime %v, want %v", f.Name, st.ModTime(), f.Modified)
				}

				// Registered decompressor path through f.Open.
				rc, err := f.Open()
				if err != nil {
					t.Fatal(err)
				}
				viaOpen, err := io.ReadAll(rc)
				rc.Close()
				if err != nil {
					t.Fatalf("%s: f.Open read: %v", f.Name, err)
				}
				if !bytes.Equal(viaOpen, want) {
					t.Errorf("%s (method %d): registered f.Open output differs", f.Name, f.Method)
				}
			}
			t.Logf("%d files, methods %v", len(z.File), methods)
		})
	}
}

func TestChecksumMismatch(t *testing.T) {
	archives := testArchives(t)
	z, err := zip.OpenReader(archives[1])
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	f := *z.File[0]
	f.CRC32 ^= 1
	rc, err := Open(&f)
	if err != nil {
		t.Fatal(err)
	}
	defer rc.Close()
	if _, err := io.ReadAll(rc); err == nil {
		t.Fatal("expected checksum error")
	}
}
