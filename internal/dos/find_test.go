package dos

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/mrdon/twvault/internal/cpu"
)

// copyGameFiles copies the game's .ANS files plus a few others into a
// temp dir, or skips the test if the game isn't available.
func copyGameFiles(t *testing.T) (string, []string) {
	t.Helper()
	src := gameDir(t)
	entries, err := os.ReadDir(src)
	if err != nil {
		t.Skip("game files not available")
	}
	dir := t.TempDir()
	var ans []string
	for _, e := range entries {
		n := e.Name()
		up := strings.ToUpper(n)
		if e.IsDir() || !(strings.HasSuffix(up, ".ANS") || strings.HasSuffix(up, ".DAT")) {
			continue
		}
		data, err := os.ReadFile(filepath.Join(src, n))
		if err != nil {
			t.Fatal(err)
		}
		// lower-case some names to exercise case-insensitive matching
		if len(ans)%2 == 0 {
			n = strings.ToLower(n)
		}
		if err := os.WriteFile(filepath.Join(dir, n), data, 0o644); err != nil {
			t.Fatal(err)
		}
		if strings.HasSuffix(up, ".ANS") {
			ans = append(ans, up)
		}
	}
	sort.Strings(ans)
	return dir, ans
}

func findAll(t *testing.T, m *Machine, pattern string, attr uint16) []string {
	t.Helper()
	c := m.CPU
	c.S[cpu.DS], c.R[cpu.DX] = testSeg, 0x3000
	mustCall(t, m, 0x1A00)
	putStr(m, 0x100, pattern)
	c.R[cpu.DX], c.R[cpu.CX] = 0x100, attr
	var names []string
	ax := uint16(0x4E00)
	for {
		r, cf := call(t, m, ax)
		if cf {
			if r != 0x12 {
				t.Fatalf("find error %X", r)
			}
			break
		}
		names = append(names, m.asciiz(testSeg, 0x3000+0x1E))
		ax = 0x4F00
	}
	return names
}

func TestFindAnsFiles(t *testing.T) {
	dir, want := copyGameFiles(t)
	if err := os.Mkdir(filepath.Join(dir, "SubDir"), 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "longfilename.ans"), nil, 0o644)
	m := newTestMachine(t, dir)
	got := findAll(t, m, `C:\*.ANS`, 0x00)
	sort.Strings(got)
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("got %v\nwant %v", got, want)
	}

	// DTA fields for a known file
	names := findAll(t, m, "twhello.ans", 0)
	if len(names) != 1 || names[0] != "TWHELLO.ANS" {
		t.Fatalf("exact match %v", names)
	}
	st, _ := os.Stat(m.FS.Resolve("TWHELLO.ANS"))
	size := uint32(m.CPU.Read16(testSeg, 0x3000+0x1A)) | uint32(m.CPU.Read16(testSeg, 0x3000+0x1C))<<16
	if int64(size) != st.Size() || m.CPU.Read8(testSeg, 0x3000+0x15) != 0x20 {
		t.Fatalf("size %d attr %X", size, m.CPU.Read8(testSeg, 0x3000+0x15))
	}

	if d := findAll(t, m, "*.*", 0); containsName(d, "SUBDIR") {
		t.Fatal("directory returned without 0x10")
	}
	if d := findAll(t, m, "*.*", 0x10); !containsName(d, "SUBDIR") {
		t.Fatal("directory not returned with 0x10")
	}
	if d := findAll(t, m, "SHIP?.ANS", 0); len(d) != 9 {
		t.Fatalf("SHIP?.ANS = %v", d)
	}
	if d := findAll(t, m, "*.*", 0x08); len(d) != 0 {
		t.Fatalf("volume label %v", d)
	}
	if d := findAll(t, m, "*.XYZ", 0); len(d) != 0 {
		t.Fatalf("no match %v", d)
	}
}

func containsName(names []string, n string) bool {
	for _, x := range names {
		if x == n {
			return true
		}
	}
	return false
}
