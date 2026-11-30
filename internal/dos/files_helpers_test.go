package dos

import (
	"bytes"
	"testing"

	"github.com/mrdon/twvault/internal/cpu"
)

const testSeg = 0x2000

func newTestMachine(t *testing.T, root string) *Machine {
	t.Helper()
	if root == "" {
		root = t.TempDir()
	}
	var buf bytes.Buffer
	m := New(root, Console{Out: &buf, In: NewInput()})
	t.Cleanup(m.files.closeAll)
	return m
}

// putStr stores an ASCIIZ string at testSeg:off.
func putStr(m *Machine, off uint16, s string) {
	m.writeBytes(testSeg, off, append([]byte(s), 0))
}

// call runs an int21 file function with the given AX and returns AX and CF.
func call(t *testing.T, m *Machine, ax uint16) (uint16, bool) {
	t.Helper()
	c := m.CPU
	c.R[cpu.AX] = ax
	c.SetCF(false)
	if !m.int21File(byte(ax >> 8)) {
		t.Fatalf("int21 %04X not handled", ax)
	}
	return c.R[cpu.AX], c.Flags&cpu.FlagCF != 0
}

// mustCall is call that fails the test on CF=1.
func mustCall(t *testing.T, m *Machine, ax uint16) uint16 {
	t.Helper()
	r, cf := call(t, m, ax)
	if cf {
		t.Fatalf("int21 AX=%04X failed with error %d", ax, r)
	}
	return r
}

// wantErr checks that the call fails with the given DOS error.
func wantErr(t *testing.T, m *Machine, ax, code uint16) {
	t.Helper()
	r, cf := call(t, m, ax)
	if !cf || r != code {
		t.Fatalf("int21 AX=%04X: got AX=%X CF=%v, want error %X", ax, r, cf, code)
	}
}

// open opens name (stored at offset 0) with the given mode byte.
func open(t *testing.T, m *Machine, name string, mode byte) uint16 {
	t.Helper()
	putStr(m, 0, name)
	m.CPU.S[cpu.DS], m.CPU.R[cpu.DX] = testSeg, 0
	return mustCall(t, m, 0x3D00|uint16(mode))
}

func create(t *testing.T, m *Machine, name string) uint16 {
	t.Helper()
	putStr(m, 0, name)
	m.CPU.S[cpu.DS], m.CPU.R[cpu.DX], m.CPU.R[cpu.CX] = testSeg, 0, 0
	return mustCall(t, m, 0x3C00)
}

func writeH(t *testing.T, m *Machine, h uint16, data string) {
	t.Helper()
	m.writeBytes(testSeg, 0x1000, []byte(data))
	m.CPU.R[cpu.BX], m.CPU.R[cpu.CX] = h, uint16(len(data))
	m.CPU.S[cpu.DS], m.CPU.R[cpu.DX] = testSeg, 0x1000
	if n := mustCall(t, m, 0x4000); int(n) != len(data) {
		t.Fatalf("wrote %d, want %d", n, len(data))
	}
}

func readH(t *testing.T, m *Machine, h uint16, n int) string {
	t.Helper()
	m.CPU.R[cpu.BX], m.CPU.R[cpu.CX] = h, uint16(n)
	m.CPU.S[cpu.DS], m.CPU.R[cpu.DX] = testSeg, 0x2000
	got := mustCall(t, m, 0x3F00)
	return string(m.readBytes(testSeg, 0x2000, int(got)))
}

func seekH(t *testing.T, m *Machine, h uint16, whence byte, off int32) uint32 {
	t.Helper()
	m.CPU.R[cpu.BX] = h
	m.CPU.R[cpu.CX], m.CPU.R[cpu.DX] = uint16(uint32(off)>>16), uint16(off)
	lo := mustCall(t, m, 0x4200|uint16(whence))
	return uint32(m.CPU.R[cpu.DX])<<16 | uint32(lo)
}

func closeH(t *testing.T, m *Machine, h uint16) {
	t.Helper()
	m.CPU.R[cpu.BX] = h
	mustCall(t, m, 0x3E00)
}

// lockH locks (al=0) or unlocks (al=1) a range, returning AX and CF.
func lockH(t *testing.T, m *Machine, h uint16, al byte, off, n uint32) (uint16, bool) {
	t.Helper()
	c := m.CPU
	c.R[cpu.BX] = h
	c.R[cpu.CX], c.R[cpu.DX] = uint16(off>>16), uint16(off)
	c.R[cpu.SI], c.R[cpu.DI] = uint16(n>>16), uint16(n)
	return call(t, m, 0x5C00|uint16(al))
}
