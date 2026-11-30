package dos

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/cpu"
)

// loadedCOM returns a machine running a trivial .COM program.
func loadedCOM(t *testing.T) *Machine {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "T.COM"), []byte{0xCD, 0x20}, 0o644); err != nil {
		t.Fatal(err)
	}
	m, _ := newLoaderMachine(dir)
	if err := m.Load("T.COM", "", nil); err != nil {
		t.Fatal(err)
	}
	return m
}

// call21 invokes an int21 process service directly.
func call21(t *testing.T, m *Machine, ax uint16) bool {
	t.Helper()
	m.CPU.R[cpu.AX] = ax
	m.CPU.SetCF(false)
	if !m.int21Process(byte(ax >> 8)) {
		t.Fatalf("AH=%02X not handled", ax>>8)
	}
	return m.CPU.Flags&cpu.FlagCF != 0
}

func TestMemoryAllocResizeFree(t *testing.T) {
	m := loadedCOM(t)
	c := m.CPU
	// A .COM owns all memory: allocation fails, reporting 0 free.
	c.R[cpu.BX] = 0x100
	if !call21(t, m, 0x4800) || c.R[cpu.AX] != errNoMemory || c.R[cpu.BX] != 0 {
		t.Fatalf("alloc: CF clear or AX=%04X BX=%04X", c.R[cpu.AX], c.R[cpu.BX])
	}
	// Shrink the program block to 64K.
	c.S[cpu.ES], c.R[cpu.BX] = m.psp, 0x1000
	if call21(t, m, 0x4A00) {
		t.Fatalf("shrink failed AX=%04X", c.R[cpu.AX])
	}
	if top := c.Read16(m.psp, 2); top != m.psp+0x1000 {
		t.Errorf("PSP top %04X", top)
	}
	// Query largest block.
	c.R[cpu.BX] = 0xFFFF
	if !call21(t, m, 0x4800) {
		t.Fatal("FFFF alloc succeeded")
	}
	largest := c.R[cpu.BX]
	if want := memTopSeg - (m.psp + 0x1000) - 1; largest != want {
		t.Errorf("largest %04X want %04X", largest, want)
	}
	c.R[cpu.BX] = 0x200
	if call21(t, m, 0x4800) {
		t.Fatal("alloc failed")
	}
	blk := c.R[cpu.AX]
	if b, _ := m.readMCB(blk - 1); b.owner != m.psp || b.size != 0x200 {
		t.Errorf("block %+v", b)
	}
	// Grow it in place, then try too far.
	c.S[cpu.ES], c.R[cpu.BX] = blk, 0x400
	if call21(t, m, 0x4A00) {
		t.Fatal("grow failed")
	}
	c.S[cpu.ES], c.R[cpu.BX] = blk, 0xF000
	if !call21(t, m, 0x4A00) || c.R[cpu.AX] != errNoMemory || c.R[cpu.BX] != largest {
		t.Errorf("overgrow AX=%04X BX=%04X", c.R[cpu.AX], c.R[cpu.BX])
	}
	c.S[cpu.ES] = blk
	if call21(t, m, 0x4900) {
		t.Fatal("free failed")
	}
	c.S[cpu.ES] = 0x1234
	if !call21(t, m, 0x4900) || c.R[cpu.AX] != errBadMemBlock {
		t.Error("free of bogus block succeeded")
	}
	c.R[cpu.BX] = 0xFFFF
	call21(t, m, 0x4800)
	if c.R[cpu.BX] != largest {
		t.Errorf("after free largest %04X want %04X", c.R[cpu.BX], largest)
	}
	checkChain(t, m)
}

func TestVectorsAndMisc(t *testing.T) {
	m := loadedCOM(t)
	c := m.CPU
	c.S[cpu.DS], c.R[cpu.DX] = 0x1234, 0x5678
	call21(t, m, 0x2560)
	c.S[cpu.ES], c.R[cpu.BX] = 0, 0
	call21(t, m, 0x3560)
	if c.S[cpu.ES] != 0x1234 || c.R[cpu.BX] != 0x5678 {
		t.Errorf("vector %04X:%04X", c.S[cpu.ES], c.R[cpu.BX])
	}
	call21(t, m, 0x3000)
	if c.R[cpu.AX] != 5 {
		t.Errorf("version %04X", c.R[cpu.AX])
	}
	c.R[cpu.CX], c.R[cpu.DX] = 0x4445, 0x5351 // 'DE' 'SQ'
	call21(t, m, 0x2B01)
	if c.AL() != 0xFF {
		t.Error("DESQview detected")
	}
	call21(t, m, 0x2A00)
	if y := c.R[cpu.CX]; y != uint16(time.Now().Year()) {
		t.Errorf("year %d", y)
	}
	call21(t, m, 0x5200)
	if c.Read16(c.S[cpu.ES], c.R[cpu.BX]-2) != firstMCBSeg {
		t.Error("list of lists first MCB")
	}
	call21(t, m, 0x3400)
	if c.Read8(c.S[cpu.ES], c.R[cpu.BX]) != 0 {
		t.Error("InDOS not zero")
	}
	call21(t, m, 0x6200)
	if c.R[cpu.BX] != m.psp {
		t.Error("get PSP")
	}
	c.S[cpu.DS], c.R[cpu.DX] = 0x2000, 0
	call21(t, m, 0x3800)
	if c.Read8(0x2000, 2) != '$' || c.Read8(0x2000, 9) != '.' || c.R[cpu.BX] != 1 {
		t.Error("country info")
	}
	if !call21(t, m, 0x4B00) || c.R[cpu.AX] != errFileNotFound {
		t.Error("exec should fail")
	}
	call21(t, m, 0x4C07)
	if !m.exited || m.exitCode != 7 {
		t.Error("terminate")
	}
}

func TestParseFCB(t *testing.T) {
	cases := []struct {
		in, name string
		flags    byte
		drive    byte
		used     int
		al       byte
	}{
		{"foo.bar rest", "FOO     BAR", 1, 0, 7, 0},
		{"  ;c:tw*.d?t", "TW??????D?T", 1, 3, 12, 1},
		{`\NOCOM`, "           ", 1, 0, 0, 0},
		{"a:x", "X          ", 0, 1, 3, 0xFF},
		{"LONGFILENAME.TEXT", "LONGFILETEX", 0, 0, 17, 0},
	}
	for _, tc := range cases {
		m := loadedCOM(t)
		c := m.CPU
		m.writeBytes(0x2000, 0, append([]byte(tc.in), 0))
		c.S[cpu.DS], c.R[cpu.SI] = 0x2000, 0
		c.S[cpu.ES], c.R[cpu.DI] = 0x3000, 0
		call21(t, m, 0x2900|uint16(tc.flags))
		name := string(m.readBytes(0x3000, 1, 11))
		if name != tc.name || c.Read8(0x3000, 0) != tc.drive || int(c.R[cpu.SI]) != tc.used || c.AL() != tc.al {
			t.Errorf("%q: name %q drive %d si %d al %02X", tc.in, name, c.Read8(0x3000, 0), c.R[cpu.SI], c.AL())
		}
	}
}

// intEvent is one host interrupt call observed by traceRun.
type intEvent struct {
	n      byte
	ax, bx uint16
	caller string
	path   string // DS:DX file name for path-taking DOS calls
}

func (e intEvent) key() string {
	ah, al := byte(e.ax>>8), byte(e.ax)
	switch {
	case e.n == 0x21 && strings.IndexByte(subFuncs, ah) >= 0, e.n == 0x10 && ah == 0x11:
		return fmt.Sprintf("INT %02X AH=%02X AL=%02X", e.n, ah, al)
	case e.n == 0x21, e.n == 0x10, e.n == 0x16, e.n == 0x1A, e.n == 0x2F, e.n == 0x67:
		return fmt.Sprintf("INT %02X AH=%02X", e.n, ah)
	}
	return fmt.Sprintf("INT %02X", e.n)
}

// subFuncs are INT 21h functions whose AL selects a subfunction or vector.
const subFuncs = "\x25\x2B\x30\x33\x35\x3D\x42\x43\x44\x4B\x57\x58\x5D\x5E\x5F\x65\x66\x6C"

// pathFuncs are the INT 21h functions taking an ASCIIZ path in DS:DX.
const pathFuncs = "\x39\x3A\x3B\x3C\x3D\x41\x43\x4B\x4E\x56\x5B"

// traceRun steps the machine like Run, recording each host interrupt.
func traceRun(m *Machine, shim *fileShim, maxSteps int, maxTime time.Duration) ([]intEvent, error) {
	c := m.CPU
	var evs []intEvent
	polls := 0
	deadline := time.Now().Add(maxTime)
	for i := 0; i < maxSteps && !m.exited; i++ {
		if c.S[cpu.CS] == stubSeg && c.Read8(c.S[cpu.CS], c.IP) == cpu.TrapOpcode {
			sp := c.R[cpu.SP]
			caller := fmt.Sprintf("%04X:%04X", c.Read16(c.S[cpu.SS], sp+2), c.Read16(c.S[cpu.SS], sp))
			e := intEvent{n: c.Read8(c.S[cpu.CS], c.IP+1), ax: c.R[cpu.AX], bx: c.R[cpu.BX], caller: caller}
			if e.n == 0x21 && strings.IndexByte(pathFuncs, byte(e.ax>>8)) >= 0 {
				e.path = m.asciiz(c.S[cpu.DS], c.R[cpu.DX])
			}
			evs = append(evs, e)
			if polls++; e.n != 0x16 || e.ax>>8 != 0x01 {
				polls = 0
			} else if polls > 200 {
				return evs, fmt.Errorf("waiting for keyboard input (INT 16h AH=01 polling)")
			}
			if e.n == 0x21 && shim != nil && shim.handle() {
				continue
			}
		}
		if err := c.Step(); err != nil {
			return evs, m.faultErr(err)
		}
		if c.Halted {
			c.Halted = false
		}
		if i%4096 == 0 {
			m.timerTick()
			if time.Now().After(deadline) {
				return evs, fmt.Errorf("time limit after %d steps", i)
			}
		}
	}
	if m.exited {
		return evs, &ErrExit{Code: m.exitCode}
	}
	return evs, fmt.Errorf("step limit")
}

// TestSmokeTW2002 runs the real game for a bounded number of instructions
// and logs the DOS/BIOS calls it makes (go test -v -run Smoke).
func TestSmokeTW2002(t *testing.T) {
	if testing.Short() {
		t.Skip("short")
	}
	for _, tc := range []struct {
		args string
		shim bool
	}{{"-LOCL \\NOCOM", false}, {"-DOOR \\NOCOM", false}, {"-LOCL \\NOCOM", true}, {"-DOOR \\NOCOM", true}} {
		args := tc.args
		name := strings.Fields(args)[0]
		if tc.shim {
			name += "+fileshim"
		}
		t.Run(name, func(t *testing.T) {
			dir := copyGame(t)
			m, out := newLoaderMachine(dir)
			if err := m.Load("TW2002.EXE", args, []string{"COMSPEC=C:\\COMMAND.COM", "PATH=C:\\"}); err != nil {
				t.Fatal(err)
			}
			var shim *fileShim
			if tc.shim {
				shim = newFileShim(m)
				defer shim.close()
			}
			evs, err := traceRun(m, shim, 5_000_000, 10*time.Second)
			seen := map[string]bool{}
			var distinct []string
			for _, e := range evs {
				if k := e.key(); !seen[k] {
					seen[k] = true
					distinct = append(distinct, k+" from "+e.caller)
				}
			}
			t.Logf("stopped: %v at %04X:%04X after %d instructions, %d interrupt calls",
				err, m.CPU.S[cpu.CS], m.CPU.IP, m.CPU.Cycles, len(evs))
			for i, d := range distinct {
				if i < 80 {
					t.Logf("distinct %2d: %s", i, d)
				}
			}
			for i, e := range evs {
				if i < 100 || i >= len(evs)-10 {
					t.Logf("call %4d: %s BX=%04X from %s %s", i, e.key(), e.bx, e.caller, e.path)
				}
			}
			t.Logf("console output (%d bytes): %q", out.Len(), out.String())
			if shim != nil {
				t.Logf("handle writes: %q", shim.out.String())
			}
			t.Logf("screen:\n%s", screenText(m))
		})
	}
}
