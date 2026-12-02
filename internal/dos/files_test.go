package dos

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/mrdon/twvault/internal/cpu"
)

func TestCreateWriteSeekRead(t *testing.T) {
	m := newTestMachine(t, "")
	h := create(t, m, `C:\TEST.DAT`)
	if h < 5 {
		t.Fatalf("handle %d collides with predefined handles", h)
	}
	writeH(t, m, h, "hello world")
	if pos := seekH(t, m, h, 0, 6); pos != 6 {
		t.Fatalf("seek = %d", pos)
	}
	if got := readH(t, m, h, 100); got != "world" {
		t.Fatalf("read %q", got)
	}
	if got := readH(t, m, h, 100); got != "" {
		t.Fatalf("read at EOF %q", got)
	}
	if pos := seekH(t, m, h, 2, -5); pos != 6 {
		t.Fatalf("seek from end = %d", pos)
	}
	if pos := seekH(t, m, h, 1, -6); pos != 0 {
		t.Fatalf("seek relative = %d", pos)
	}
	closeH(t, m, h)
	m.CPU.R[cpu.BX] = h
	wantErr(t, m, 0x3E00, 6)
	data, err := os.ReadFile(filepath.Join(m.FS.Root, "TEST.DAT"))
	if err != nil || string(data) != "hello world" {
		t.Fatalf("host file %q %v", data, err)
	}
}

func TestZeroLengthWriteTruncates(t *testing.T) {
	m := newTestMachine(t, "")
	h := create(t, m, "TRUNC.DAT")
	writeH(t, m, h, "0123456789")
	seekH(t, m, h, 0, 4)
	m.CPU.R[cpu.BX], m.CPU.R[cpu.CX] = h, 0
	if n := mustCall(t, m, 0x4000); n != 0 {
		t.Fatalf("AX=%d", n)
	}
	seekH(t, m, h, 0, 8) // extend
	m.CPU.R[cpu.BX], m.CPU.R[cpu.CX] = h, 0
	mustCall(t, m, 0x4000)
	closeH(t, m, h)
	data, _ := os.ReadFile(filepath.Join(m.FS.Root, "TRUNC.DAT"))
	if string(data) != "0123\x00\x00\x00\x00" {
		t.Fatalf("got %q", data)
	}
}

func TestCaseInsensitiveOpen(t *testing.T) {
	m := newTestMachine(t, "")
	if err := os.WriteFile(filepath.Join(m.FS.Root, "MiXed.Dat"), []byte("abc"), 0o644); err != nil {
		t.Fatal(err)
	}
	h := open(t, m, `c:\mixed.dat`, 0)
	if got := readH(t, m, h, 10); got != "abc" {
		t.Fatalf("got %q", got)
	}
	// read-only handle rejects writes
	m.writeBytes(testSeg, 0x1000, []byte("x"))
	m.CPU.R[cpu.BX], m.CPU.R[cpu.CX], m.CPU.R[cpu.DX] = h, 1, 0x1000
	wantErr(t, m, 0x4000, 5)
}

func TestOpenErrors(t *testing.T) {
	m := newTestMachine(t, "")
	putStr(m, 0, "MISSING.DAT")
	m.CPU.S[cpu.DS], m.CPU.R[cpu.DX] = testSeg, 0
	wantErr(t, m, 0x3D02, 2)
	wantErr(t, m, 0x3D00, 2)
	putStr(m, 0, `NODIR\MISSING.DAT`)
	wantErr(t, m, 0x3D00, 3)

	// read-only attribute
	h := create(t, m, "RO.DAT")
	closeH(t, m, h)
	putStr(m, 0, "RO.DAT")
	m.CPU.R[cpu.CX] = 0x01
	mustCall(t, m, 0x4301)
	st, _ := os.Stat(filepath.Join(m.FS.Root, "RO.DAT"))
	if st.Mode().Perm() != 0o444 {
		t.Fatalf("perm %v", st.Mode().Perm())
	}
	if a := mustCall(t, m, 0x4300); m.CPU.R[cpu.CX] != 0x21 {
		t.Fatalf("attr CX=%X AX=%X", m.CPU.R[cpu.CX], a)
	}
	if os.Getuid() != 0 {
		wantErr(t, m, 0x3D02, 5)
	}
	open(t, m, "RO.DAT", 0)

	// create-new fails on existing file
	putStr(m, 0, "RO.DAT")
	m.CPU.R[cpu.DX] = 0
	wantErr(t, m, 0x5B00, 0x50)
}

func TestDupSharesFilePointer(t *testing.T) {
	m := newTestMachine(t, "")
	h := create(t, m, "DUP.DAT")
	writeH(t, m, h, "abcdef")
	seekH(t, m, h, 0, 0)
	m.CPU.R[cpu.BX] = h
	h2 := mustCall(t, m, 0x4500)
	if h2 == h {
		t.Fatal("dup returned same handle")
	}
	if got := readH(t, m, h, 2); got != "ab" {
		t.Fatalf("got %q", got)
	}
	if got := readH(t, m, h2, 2); got != "cd" {
		t.Fatalf("dup pointer not shared: %q", got)
	}
	closeH(t, m, h)
	if got := readH(t, m, h2, 2); got != "ef" {
		t.Fatalf("after closing original: %q", got)
	}
	// force dup onto handle 10
	m.CPU.R[cpu.BX], m.CPU.R[cpu.CX] = h2, 10
	mustCall(t, m, 0x4600)
	if pos := seekH(t, m, 10, 1, 0); pos != 6 {
		t.Fatalf("dup2 pos %d", pos)
	}
	closeH(t, m, h2)
	closeH(t, m, 10)
}

func TestDirectories(t *testing.T) {
	m := newTestMachine(t, "")
	c := m.CPU
	putStr(m, 0, `C:\SUB`)
	c.S[cpu.DS], c.R[cpu.DX] = testSeg, 0
	mustCall(t, m, 0x3900)
	wantErr(t, m, 0x3900, 5)
	putStr(m, 0, `sub`)
	mustCall(t, m, 0x3B00)
	c.R[cpu.DX], c.R[cpu.SI] = 0, 0x100
	mustCall(t, m, 0x4700)
	if got := m.asciiz(testSeg, 0x100); got != "SUB" {
		t.Fatalf("cwd %q", got)
	}
	h := create(t, m, "IN.DAT")
	closeH(t, m, h)
	if _, err := os.Stat(filepath.Join(m.FS.Root, "SUB", "IN.DAT")); err != nil {
		t.Fatal(err)
	}
	putStr(m, 0, `\NOPE`)
	c.R[cpu.DX] = 0
	wantErr(t, m, 0x3B00, 3)
	putStr(m, 0, `..`)
	mustCall(t, m, 0x3B00)
	c.R[cpu.DX], c.R[cpu.SI] = 0, 0x100
	mustCall(t, m, 0x4700)
	if got := m.asciiz(testSeg, 0x100); got != "" {
		t.Fatalf("cwd %q", got)
	}
	putStr(m, 0, `SUB\IN.DAT`)
	c.R[cpu.DX] = 0
	mustCall(t, m, 0x4100)
	wantErr(t, m, 0x4100, 2)
	putStr(m, 0, `SUB`)
	mustCall(t, m, 0x3A00)
}

func TestRenameDelete(t *testing.T) {
	m := newTestMachine(t, "")
	c := m.CPU
	closeH(t, m, create(t, m, "OLD.DAT"))
	closeH(t, m, create(t, m, "TAKEN.DAT"))
	putStr(m, 0, "old.dat")
	putStr(m, 0x80, "NEW.DAT")
	c.S[cpu.DS], c.R[cpu.DX], c.S[cpu.ES], c.R[cpu.DI] = testSeg, 0, testSeg, 0x80
	mustCall(t, m, 0x5600)
	wantErr(t, m, 0x5600, 2)
	putStr(m, 0, "NEW.DAT")
	putStr(m, 0x80, "TAKEN.DAT")
	wantErr(t, m, 0x5600, 5)
	if _, err := os.Stat(filepath.Join(m.FS.Root, "NEW.DAT")); err != nil {
		t.Fatal(err)
	}
	mustCall(t, m, 0x4100)
	if _, err := os.Stat(filepath.Join(m.FS.Root, "NEW.DAT")); !os.IsNotExist(err) {
		t.Fatal("not deleted")
	}
}

func TestIoctlDeviceInfo(t *testing.T) {
	m := newTestMachine(t, "")
	c := m.CPU
	for h, want := range map[uint16]uint16{0: 0x80D3, 1: 0x80D3} {
		c.R[cpu.BX] = h
		mustCall(t, m, 0x4400)
		if c.R[cpu.DX] != want {
			t.Fatalf("handle %d info %04X", h, c.R[cpu.DX])
		}
	}
	nul := open(t, m, "NUL", 2)
	c.R[cpu.BX] = nul
	mustCall(t, m, 0x4400)
	if c.R[cpu.DX] != 0x8084 {
		t.Fatalf("NUL info %04X", c.R[cpu.DX])
	}
	if got := readH(t, m, nul, 10); got != "" {
		t.Fatalf("NUL read %q", got)
	}
	writeH(t, m, nul, "discard")

	closeH(t, m, create(t, m, "F.DAT"))
	h := open(t, m, "F.DAT", 2)
	c.R[cpu.BX] = h
	mustCall(t, m, 0x4400)
	if c.R[cpu.DX] != 0x42 {
		t.Fatalf("file info %04X", c.R[cpu.DX])
	}
	writeH(t, m, h, "x")
	c.R[cpu.BX] = h
	mustCall(t, m, 0x4400)
	if c.R[cpu.DX] != 0x02 {
		t.Fatalf("written file info %04X", c.R[cpu.DX])
	}
	c.R[cpu.BX] = 99
	wantErr(t, m, 0x4400, 6)
	c.R[cpu.BX] = 1
	if mustCall(t, m, 0x4407); c.AL() != 0xFF {
		t.Fatal("output status")
	}
}

func TestExtendedOpen(t *testing.T) {
	m := newTestMachine(t, "")
	c := m.CPU
	putStr(m, 0, "EXT.DAT")
	c.S[cpu.DS], c.R[cpu.SI] = testSeg, 0
	c.R[cpu.BX], c.R[cpu.CX], c.R[cpu.DX] = 0x42, 0, 0x01 // open only
	wantErr(t, m, 0x6C00, 2)
	c.R[cpu.BX], c.R[cpu.CX], c.R[cpu.DX] = 0x42, 0, 0x11 // open or create
	h := mustCall(t, m, 0x6C00)
	if c.R[cpu.CX] != resCreated {
		t.Fatalf("CX=%d", c.R[cpu.CX])
	}
	writeH(t, m, h, "data")
	closeH(t, m, h)
	c.R[cpu.SI], c.R[cpu.BX], c.R[cpu.CX], c.R[cpu.DX] = 0, 0x42, 0, 0x11
	h = mustCall(t, m, 0x6C00)
	if c.R[cpu.CX] != resOpened || readH(t, m, h, 10) != "data" {
		t.Fatal("reopen")
	}
	closeH(t, m, h)
	c.R[cpu.SI], c.R[cpu.BX], c.R[cpu.CX], c.R[cpu.DX] = 0, 0x42, 0, 0x12
	h = mustCall(t, m, 0x6C00)
	if c.R[cpu.CX] != resReplaced || readH(t, m, h, 10) != "" {
		t.Fatal("replace")
	}
}

func TestCreateTemp(t *testing.T) {
	m := newTestMachine(t, "")
	putStr(m, 0, `C:\`)
	m.CPU.S[cpu.DS], m.CPU.R[cpu.DX], m.CPU.R[cpu.CX] = testSeg, 0, 0
	h := mustCall(t, m, 0x5A00)
	name := m.asciiz(testSeg, 0)
	if len(name) != 11 {
		t.Fatalf("temp name %q", name)
	}
	closeH(t, m, h)
	if _, err := os.Stat(m.FS.Resolve(name)); err != nil {
		t.Fatal(err)
	}
}

func TestFileTime(t *testing.T) {
	m := newTestMachine(t, "")
	h := create(t, m, "T.DAT")
	c := m.CPU
	c.R[cpu.BX], c.R[cpu.CX], c.R[cpu.DX] = h, 12<<11|34<<5|28, (1992-1980)<<9|3<<5|15
	mustCall(t, m, 0x5701)
	c.R[cpu.CX], c.R[cpu.DX] = 0, 0
	mustCall(t, m, 0x5700)
	if c.R[cpu.CX] != 12<<11|34<<5|28 || c.R[cpu.DX] != (1992-1980)<<9|3<<5|15 {
		t.Fatalf("time %04X date %04X", c.R[cpu.CX], c.R[cpu.DX])
	}
}

// DOS names are space-padded 8.3 fields: trailing spaces are not part of
// the name.
func TestResolveTrimsPadding(t *testing.T) {
	f := NewFS(t.TempDir())
	for _, p := range []string{`.\TWVAULT.TWH `, `TWVAULT .TWH`, `twvault.twh`} {
		if got := filepath.Base(f.Resolve(p)); got != "TWVAULT.TWH" {
			t.Errorf("Resolve(%q) = %q, want TWVAULT.TWH", p, got)
		}
	}
}
