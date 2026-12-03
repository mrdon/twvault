package dos

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mrdon/twvault/internal/cpu"
)

// gameDir locates the original game files: $TW_GAME_DIR, or a "game"
// directory next to (or above) the repo.
func gameDir(t *testing.T) string {
	t.Helper()
	cands := []string{os.Getenv("TW_GAME_DIR"), "../../game", "../../../game"}
	for _, d := range cands {
		if d == "" {
			continue
		}
		if _, err := os.Stat(filepath.Join(d, "TW2002.EXE")); err == nil {
			return d
		}
	}
	t.Skip("game files not found; set TW_GAME_DIR")
	return ""
}

// copyGame copies the named game files (all files if none) into a temp dir.
func copyGame(t *testing.T, names ...string) string {
	t.Helper()
	src := gameDir(t)
	dst := t.TempDir()
	if len(names) == 0 {
		ents, err := os.ReadDir(src)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range ents {
			if !e.IsDir() {
				names = append(names, e.Name())
			}
		}
	}
	for _, n := range names {
		b, err := os.ReadFile(filepath.Join(src, n))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dst, n), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dst
}

func newLoaderMachine(dir string) (*Machine, *bytes.Buffer) {
	var buf bytes.Buffer
	return New(dir, Console{Out: &buf, In: NewInput()}), &buf
}

// checkChain verifies the MCB chain covers memory up to memTopSeg.
func checkChain(t *testing.T, m *Machine) []mcb {
	t.Helper()
	bs := m.mcbs()
	if len(bs) == 0 {
		t.Fatal("empty MCB chain")
	}
	last := bs[len(bs)-1]
	if !last.last {
		t.Fatal("MCB chain doesn't end with Z block")
	}
	if end := last.seg + last.size + 1; end != memTopSeg {
		t.Fatalf("MCB chain ends at %04X, want %04X", end, memTopSeg)
	}
	return bs
}

func envStrings(m *Machine, seg uint16) ([]string, string) {
	var vars []string
	off := uint16(0)
	for m.CPU.Read8(seg, off) != 0 {
		s := m.asciiz(seg, off)
		vars = append(vars, s)
		off += uint16(len(s)) + 1
	}
	off++
	if n := m.CPU.Read16(seg, off); n != 1 {
		return vars, ""
	}
	return vars, m.asciiz(seg, off+2)
}

func testLoadEXE(t *testing.T, exe string) {
	dir := copyGame(t, exe)
	m, _ := newLoaderMachine(dir)
	env := []string{"COMSPEC=C:\\COMMAND.COM", "PATH=C:\\"}
	if err := m.Load(strings.ToLower(exe), "-LOCL \\NOCOM", env); err != nil {
		t.Fatal(err)
	}
	c := m.CPU
	p := m.psp
	data, _ := os.ReadFile(filepath.Join(dir, exe))
	h, _ := parseEXEHeader(data)

	if c.S[cpu.CS] != h.cs+p+0x10 || c.IP != h.ip {
		t.Errorf("CS:IP = %04X:%04X, want %04X:%04X", c.S[cpu.CS], c.IP, h.cs+p+0x10, h.ip)
	}
	if c.S[cpu.SS] != h.ss+p+0x10 || c.R[cpu.SP] != h.sp {
		t.Errorf("SS:SP = %04X:%04X", c.S[cpu.SS], c.R[cpu.SP])
	}
	if c.S[cpu.DS] != p || c.S[cpu.ES] != p || c.R[cpu.AX] != 0 {
		t.Errorf("DS=%04X ES=%04X AX=%04X", c.S[cpu.DS], c.S[cpu.ES], c.R[cpu.AX])
	}
	if c.Flags&cpu.FlagIF == 0 || c.Flags&cpu.FlagDF != 0 {
		t.Errorf("flags %04X", c.Flags)
	}
	// relocations applied
	for i := 0; i < int(h.nReloc); i++ {
		r := int(h.relocOff) + i*4
		off := binary.LittleEndian.Uint16(data[r:])
		seg := binary.LittleEndian.Uint16(data[r+2:])
		fileOff := int(h.hdrParas)*16 + int(seg)*16 + int(off)
		orig := binary.LittleEndian.Uint16(data[fileOff:])
		if got := c.Read16(seg+p+0x10, off); got != orig+p+0x10 {
			t.Fatalf("reloc %d: %04X want %04X", i, got, orig+p+0x10)
		}
	}

	// PSP
	if c.Read16(p, 0) != 0x20CD || c.Read16(p, 0x16) != p || c.Read8(p, 0x50) != 0xCD {
		t.Error("bad PSP header")
	}
	b, _ := m.readMCB(p - 1)
	if top := c.Read16(p, 2); top != p+b.size {
		t.Errorf("PSP top %04X want %04X", top, p+b.size)
	}
	if b.owner != p || m.asciiz(p-1, 8) != strings.TrimSuffix(exe, ".EXE") {
		t.Errorf("program MCB owner %04X name %q", b.owner, m.asciiz(p-1, 8))
	}
	want := []byte{1, 1, 1, 0, 2, 0xFF}
	if got := m.readBytes(p, 0x18, 6); !bytes.Equal(got, want) {
		t.Errorf("JFT % X", got)
	}
	if c.Read16(p, 0x32) != 20 || c.Read16(p, 0x34) != 0x18 || c.Read16(p, 0x36) != p {
		t.Error("bad JFT pointer")
	}
	tail := m.readBytes(p, 0x80, 15)
	if string(tail) != "\x0D -LOCL \\NOCOM\r" {
		t.Errorf("tail %q", tail)
	}
	if got := string(m.readBytes(p, 0x5D, 11)); got != "-LOCL      " {
		t.Errorf("FCB1 %q", got)
	}
	if m.dta != [2]uint16{p, 0x80} {
		t.Errorf("dta %v", m.dta)
	}

	// environment
	envSeg := c.Read16(p, 0x2C)
	vars, prog := envStrings(m, envSeg)
	if len(vars) != 2 || vars[0] != env[0] || prog != `C:\`+exe {
		t.Errorf("env %q prog %q", vars, prog)
	}
	eb, _ := m.readMCB(envSeg - 1)
	if eb.owner != p {
		t.Errorf("env owner %04X", eb.owner)
	}

	bs := checkChain(t, m)
	if b.size < 0x10+uint16((h.imageBytes()+15)/16)+h.minAlloc {
		t.Errorf("program block too small: %04X", b.size)
	}
	if len(bs) < 2 {
		t.Errorf("chain %+v", bs)
	}
}

func TestLoadTW2002(t *testing.T)  { testLoadEXE(t, "TW2002.EXE") }
func TestLoadBigBang(t *testing.T) { testLoadEXE(t, "BIGBANG.EXE") }

func TestLoadRelativePathUsesCwd(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "GAME"), 0o755); err != nil {
		t.Fatal(err)
	}
	com := []byte{0xB8, 0x00, 0x4C, 0xCD, 0x21}
	if err := os.WriteFile(filepath.Join(dir, "GAME", "x.com"), com, 0o644); err != nil {
		t.Fatal(err)
	}
	m, _ := newLoaderMachine(dir)
	m.FS.Chdir(`\game`)
	if err := m.Load("X.COM", "", nil); err != nil {
		t.Fatal(err)
	}
	vars, prog := envStrings(m, m.CPU.Read16(m.psp, 0x2C))
	if len(vars) != 0 || prog != `C:\GAME\X.COM` {
		t.Errorf("env %q prog %q", vars, prog)
	}
	if tail := m.readBytes(m.psp, 0x80, 2); !bytes.Equal(tail, []byte{0, 0x0D}) {
		t.Errorf("tail % X", tail)
	}
}

func TestCOMExitCode(t *testing.T) {
	dir := t.TempDir()
	// mov ax,4C2Ah ; int 21h
	if err := os.WriteFile(filepath.Join(dir, "EXIT.COM"), []byte{0xB8, 0x2A, 0x4C, 0xCD, 0x21}, 0o644); err != nil {
		t.Fatal(err)
	}
	m, _ := newLoaderMachine(dir)
	if err := m.Load(`C:\EXIT.COM`, "", nil); err != nil {
		t.Fatal(err)
	}
	c := m.CPU
	if c.S[cpu.CS] != m.psp || c.IP != 0x100 || c.R[cpu.SP] != 0xFFFE || c.Read16(m.psp, 0xFFFE) != 0 {
		t.Errorf("COM regs CS:IP=%04X:%04X SP=%04X", c.S[cpu.CS], c.IP, c.R[cpu.SP])
	}
	err := m.Run()
	var ex *ErrExit
	if !errors.As(err, &ex) || ex.Code != 42 {
		t.Fatalf("Run() = %v, want exit 42", err)
	}
}

func TestLoadMissingFile(t *testing.T) {
	m, _ := newLoaderMachine(t.TempDir())
	if err := m.Load("NOPE.EXE", "", nil); err == nil {
		t.Fatal("expected error")
	}
	if bs := checkChain(t, m); len(bs) != 1 || bs[0].owner != 0 {
		t.Errorf("chain not pristine: %+v", bs)
	}
}

func TestLoadEXEInsufficientMemory(t *testing.T) {
	dir := t.TempDir()
	hdr := make([]byte, 0x40)
	copy(hdr, "MZ")
	binary.LittleEndian.PutUint16(hdr[0x02:], 0x40) // last page bytes
	binary.LittleEndian.PutUint16(hdr[0x04:], 1)    // pages
	binary.LittleEndian.PutUint16(hdr[0x08:], 2)    // header paras
	binary.LittleEndian.PutUint16(hdr[0x0A:], 0xF000)
	binary.LittleEndian.PutUint16(hdr[0x0C:], 0xFFFF)
	binary.LittleEndian.PutUint16(hdr[0x18:], 0x1C)
	if err := os.WriteFile(filepath.Join(dir, "BIG.EXE"), hdr, 0o644); err != nil {
		t.Fatal(err)
	}
	m, _ := newLoaderMachine(dir)
	if err := m.Load("BIG.EXE", "", nil); err == nil || !strings.Contains(err.Error(), "insufficient memory") {
		t.Fatalf("err = %v", err)
	}
	checkChain(t, m)
}

// StaleRAM fills an EXE's uninitialized data (minAlloc), not its image
// or the memory past it.
func TestLoadEXEStaleRAM(t *testing.T) {
	dir := t.TempDir()
	exe := make([]byte, 0x40) // 0x20 of header, 0x20 of image
	copy(exe, "MZ")
	binary.LittleEndian.PutUint16(exe[0x02:], 0x40) // last page bytes
	binary.LittleEndian.PutUint16(exe[0x04:], 1)    // pages
	binary.LittleEndian.PutUint16(exe[0x08:], 2)    // header paras
	binary.LittleEndian.PutUint16(exe[0x0A:], 4)    // minAlloc paras
	binary.LittleEndian.PutUint16(exe[0x0C:], 0xFFFF)
	binary.LittleEndian.PutUint16(exe[0x18:], 0x1C)
	for i := 0x20; i < 0x40; i++ {
		exe[i] = 0x90
	}
	if err := os.WriteFile(filepath.Join(dir, "T.EXE"), exe, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, fill := range []byte{0, 0xE5} {
		m, _ := newLoaderMachine(dir)
		m.StaleRAM = fill
		if err := m.Load("T.EXE", "", nil); err != nil {
			t.Fatal(err)
		}
		mem := m.CPU.Mem[cpu.Linear(m.psp+0x10, 0):]
		for i, want := range map[int]byte{0: 0x90, 0x1F: 0x90, 0x20: fill, 0x5F: fill, 0x60: 0} {
			if mem[i] != want {
				t.Errorf("fill %#x: byte %#x of the program is %#x, want %#x", fill, i, mem[i], want)
			}
		}
	}
}
