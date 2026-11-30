package dos

import (
	"bytes"
	"testing"

	"github.com/mrdon/twvault/internal/cpu"
)

func newFossilMachine(t *testing.T, fossil bool) (*Machine, *bytes.Buffer) {
	t.Helper()
	m, out := newConsoleMachine(t)
	if fossil {
		m.AttachFossil()
	} else {
		m.AttachSerial()
	}
	return m, out
}

// call14 runs INT 14h with AX and DX=port, returning AX.
func call14(m *Machine, ax uint16) uint16 {
	m.CPU.R[cpu.AX] = ax
	m.int14()
	return m.CPU.R[cpu.AX]
}

func initFossil(t *testing.T, m *Machine) {
	t.Helper()
	m.CPU.R[cpu.DX] = 0
	if ax := call14(m, 0x0400); ax != 0x1954 {
		t.Fatalf("init AX = %04X, want 1954", ax)
	}
}

func TestFossilSignatureAndInit(t *testing.T) {
	m, _ := newFossilMachine(t, true)
	c := m.CPU
	seg, off := c.Read16(0, 0x14*4+2), c.Read16(0, 0x14*4)
	if c.Read16(seg, off+6) != 0x1954 || c.Read8(seg, off+8) != 0x1B {
		t.Fatalf("signature at %04X:%04X+6 = %04X %02X", seg, off, c.Read16(seg, off+6), c.Read8(seg, off+8))
	}
	if c.Read8(seg, off) != cpu.TrapOpcode || c.Read8(seg, off+1) != 0x14 || c.Read8(seg, off+2) != 0xCA {
		t.Fatal("vector does not point at an INT 14h trap stub")
	}
	initFossil(t, m)
	if c.R[cpu.BX] != 0x051B {
		t.Fatalf("BX = %04X, want 051B (rev 5, max fn 1B)", c.R[cpu.BX])
	}
	// Other ports have no FOSSIL: AX is left alone.
	c.R[cpu.DX] = 1
	if ax := call14(m, 0x0400); ax != 0x0400 {
		t.Fatalf("init on port 1: AX = %04X, want unchanged", ax)
	}
	c.R[cpu.DX] = 0x00FF
	if ax := call14(m, 0x1C00); ax != 0x1954 {
		t.Fatalf("init on port FF: AX = %04X", ax)
	}
}

func TestNoFossilWithoutAttach(t *testing.T) {
	m, _ := newFossilMachine(t, false)
	if ax := call14(m, 0x0400); ax == 0x1954 {
		t.Fatal("FOSSIL answered without AttachFossil")
	}
	if m.vectorHooked(0x14) {
		t.Fatal("INT 14h vector moved without AttachFossil")
	}
}

func TestFossilTransmitReceivePeekStatus(t *testing.T) {
	m, out := newFossilMachine(t, true)
	initFossil(t, m)
	c := m.CPU
	st := call14(m, 0x0300)
	if st&0x0100 != 0 || st&0x6000 != 0x6000 || st&0x88 != 0x88 {
		t.Fatalf("idle status = %04X, want THRE/TSRE, DCD and bit 3, no data", st)
	}
	call14(m, 0x0141)
	if ax := call14(m, 0x0B42); ax != 1 {
		t.Fatalf("transmit no wait AX = %04X", ax)
	}
	if out.String() != "AB" {
		t.Fatalf("output = %q", out.String())
	}
	if ax := call14(m, 0x0C00); ax != 0xFFFF {
		t.Fatalf("peek empty = %04X", ax)
	}
	m.Console.In.Write([]byte("xy"))
	if st := call14(m, 0x0300); st&0x0100 == 0 {
		t.Fatalf("status with data = %04X", st)
	}
	if ax := call14(m, 0x0C00); ax != 'x' {
		t.Fatalf("peek = %04X", ax)
	}
	if ax := call14(m, 0x0200); ax != 'x' {
		t.Fatalf("receive = %04X", ax)
	}
	if ax := call14(m, 0x0200); ax != 'y' {
		t.Fatalf("receive = %04X", ax)
	}
	// Receive with wait and nothing queued re-runs the trap.
	c.IP = 0x100
	call14(m, 0x0200)
	if c.IP != 0xFE {
		t.Fatalf("blocking receive did not retry: IP=%04X", c.IP)
	}
	// Purge input.
	m.Console.In.Write([]byte("zz"))
	call14(m, 0x0A00)
	if ax := call14(m, 0x0C00); ax != 0xFFFF {
		t.Fatalf("peek after purge = %04X", ax)
	}
}

func TestFossilCarrier(t *testing.T) {
	m, _ := newFossilMachine(t, true)
	initFossil(t, m)
	if call14(m, 0x0300)&0x80 == 0 {
		t.Fatal("no carrier while connected")
	}
	call14(m, 0x0600) // lower DTR
	if call14(m, 0x0300)&0x80 != 0 {
		t.Fatal("carrier with DTR low")
	}
	call14(m, 0x0601)
	m.Console.In.Write([]byte("q"))
	m.Console.In.Close()
	if call14(m, 0x0300)&0x80 == 0 {
		t.Fatal("carrier dropped before pending input was read")
	}
	call14(m, 0x0200)
	if st := call14(m, 0x0300); st&0x80 != 0 || st&0x08 == 0 {
		t.Fatalf("status after hang-up = %04X, want no DCD, bit 3 set", st)
	}
	// Receive with wait doesn't block forever once the caller is gone.
	m.CPU.IP = 0x100
	call14(m, 0x0200)
	if m.CPU.IP != 0x100 {
		t.Fatal("receive blocked after hang-up")
	}
}

func TestFossilBlocks(t *testing.T) {
	m, out := newFossilMachine(t, true)
	initFossil(t, m)
	c := m.CPU
	c.S[cpu.ES], c.R[cpu.DI], c.R[cpu.CX] = 0x2000, 0x10, 5
	m.writeBytes(0x2000, 0x10, []byte("hello"))
	if ax := call14(m, 0x1900); ax != 5 || out.String() != "hello" {
		t.Fatalf("write block AX=%d out=%q", ax, out.String())
	}
	m.Console.In.Write([]byte("abc"))
	c.R[cpu.DI], c.R[cpu.CX] = 0x40, 10
	if ax := call14(m, 0x1800); ax != 3 || string(m.readBytes(0x2000, 0x40, 3)) != "abc" {
		t.Fatalf("read block AX=%d", ax)
	}
	if ax := call14(m, 0x1800); ax != 0 {
		t.Fatalf("empty read block AX=%d", ax)
	}
}

func TestFossilDriverInfo(t *testing.T) {
	m, _ := newFossilMachine(t, true)
	initFossil(t, m)
	c := m.CPU
	m.Console.In.Write([]byte("ab"))
	c.S[cpu.ES], c.R[cpu.DI], c.R[cpu.CX] = 0x2000, 0, 64
	if ax := call14(m, 0x1B00); ax != 19 {
		t.Fatalf("info AX = %d, want 19", ax)
	}
	if c.Read16(0x2000, 0) != 19 || c.Read8(0x2000, 2) != 5 {
		t.Fatalf("strsiz/majver = %d/%d", c.Read16(0x2000, 0), c.Read8(0x2000, 2))
	}
	idOff, idSeg := c.Read16(0x2000, 4), c.Read16(0x2000, 6)
	id := m.readBytes(idSeg, idOff, len(fossilIdent)+1)
	if string(id) != fossilIdent+"\x00" {
		t.Fatalf("ident = %q", id)
	}
	if c.Read16(0x2000, 8)-c.Read16(0x2000, 10) != 2 {
		t.Fatalf("ibufr %d ifree %d, want 2 bytes used", c.Read16(0x2000, 8), c.Read16(0x2000, 10))
	}
	if c.Read8(0x2000, 16) != 80 || c.Read8(0x2000, 17) != 25 {
		t.Fatal("screen size")
	}
	c.R[cpu.DI], c.R[cpu.CX] = 0x100, 4
	if ax := call14(m, 0x1B00); ax != 4 || c.Read8(0x2000, 0x104) != 0 {
		t.Fatalf("short info copy AX=%d", ax)
	}
}

func TestFossilCtrlCheck(t *testing.T) {
	m, out := newFossilMachine(t, true)
	initFossil(t, m)
	call14(m, 0x1001)
	m.Console.In.Write([]byte{'a', 0x03, 'b'})
	if ax := call14(m, 0x0200); ax != 'a' {
		t.Fatalf("got %04X", ax)
	}
	if ax := call14(m, 0x0200); ax != 'b' {
		t.Fatalf("^C not swallowed: %04X", ax)
	}
	if ax := call14(m, 0x1001); ax != 1 {
		t.Fatal("^C flag not reported")
	}
	if ax := call14(m, 0x1001); ax != 0 {
		t.Fatal("^C flag not cleared")
	}
	// Transmitter off holds output until it is turned back on.
	call14(m, 0x1002)
	call14(m, 0x0158)
	if out.Len() != 0 {
		t.Fatal("output sent with transmitter off")
	}
	call14(m, 0x1000)
	if out.String() != "X" {
		t.Fatalf("held output = %q", out.String())
	}
}

func TestFossilLocalAndMisc(t *testing.T) {
	m, out := newFossilMachine(t, true)
	initFossil(t, m)
	c := m.CPU
	if ax := call14(m, 0x0D00); ax != 0xFFFF {
		t.Fatalf("local keyboard peek = %04X", ax)
	}
	m.local.In.Write([]byte{0x0D})
	if ax := call14(m, 0x0D00); ax != 0x1C0D {
		t.Fatalf("local keyboard peek = %04X", ax)
	}
	if ax := call14(m, 0x0E00); ax != 0x1C0D {
		t.Fatalf("local keyboard read = %04X", ax)
	}
	c.R[cpu.DX] = 0x0305
	call14(m, 0x1100)
	c.R[cpu.DX] = 0
	call14(m, 0x1200)
	if c.R[cpu.DX] != 0x0305 {
		t.Fatalf("cursor = %04X", c.R[cpu.DX])
	}
	call14(m, 0x1351)
	call14(m, 0x1552)
	if got := m.Screen()[3]; got != "     QR" {
		t.Fatalf("local screen row 3 = %q", got)
	}
	if out.Len() != 0 {
		t.Fatalf("local writes reached the player: %q", out.String())
	}
	if ax := call14(m, 0x0700); ax != 0x121C || c.R[cpu.DX] != 55 {
		t.Fatalf("timer params AX=%04X DX=%d", ax, c.R[cpu.DX])
	}
}

func TestFossilTickChain(t *testing.T) {
	m, _ := newFossilMachine(t, true)
	c := m.CPU
	c.S[cpu.ES], c.R[cpu.DX] = 0x3000, 0x0010
	if ax := call14(m, 0x1601); ax != 0 {
		t.Fatalf("add AX = %04X", ax)
	}
	if !m.tickChainHooked() {
		t.Fatal("INT 1Ch not hooked")
	}
	code := m.readBytes(stubSeg, fossilTickOff, 10)
	want := []byte{0x9A, 0x10, 0x00, 0x00, 0x30, 0xEA, byte(stubOff(0x1C)), byte(stubOff(0x1C) >> 8), 0x00, 0xF0}
	if !bytes.Equal(code, want) {
		t.Fatalf("chain code % X, want % X", code, want)
	}
	c.R[cpu.DX] = 0x0020
	if ax := call14(m, 0x1600); ax != 0xFFFF {
		t.Fatal("deleting an unknown entry succeeded")
	}
	c.R[cpu.DX] = 0x0010
	if ax := call14(m, 0x1600); ax != 0 || m.vectorHooked(0x1C) {
		t.Fatalf("delete AX=%04X hooked=%v", ax, m.vectorHooked(0x1C))
	}
}

func TestBIOSSerialFallback(t *testing.T) {
	for _, fossil := range []bool{false, true} {
		m, out := newFossilMachine(t, fossil)
		c := m.CPU
		if st := call14(m, 0x00E3); st&0x80 == 0 || st&0x6000 != 0x6000 {
			t.Fatalf("init status = %04X", st)
		}
		if ax := call14(m, 0x0141); ax != 0x6041 {
			t.Fatalf("send AX = %04X", ax)
		}
		if out.String() != "A" || c.AL() != 'A' {
			t.Fatalf("output %q AL=%02X", out.String(), c.AL())
		}
		m.Console.In.Write([]byte("k"))
		if st := call14(m, 0x0300); st&0x0100 == 0 {
			t.Fatalf("status = %04X", st)
		}
		if ax := call14(m, 0x0200); ax != 'k' {
			t.Fatalf("receive = %04X", ax)
		}
		// No data: wait (retry) until the timeout, then AH bit 7.
		c.IP = 0x100
		call14(m, 0x0200)
		if c.IP != 0xFE {
			t.Fatal("receive did not wait")
		}
		m.com.deadline = m.com.deadline.Add(-biosSerialTimeout)
		c.IP = 0x100
		if ax := call14(m, 0x0200); ax&0x8000 == 0 || c.IP != 0x100 {
			t.Fatalf("receive timeout AX=%04X", ax)
		}
		c.R[cpu.DX] = 1
		if ax := call14(m, 0x0300); ax != 0x8000 {
			t.Fatalf("status on COM2 = %04X", ax)
		}
	}
}
