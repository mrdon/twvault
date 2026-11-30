package dos

import (
	"bytes"
	"testing"

	"github.com/mrdon/twvault/internal/cpu"
)

func newConsoleMachine(t *testing.T) (*Machine, *bytes.Buffer) {
	t.Helper()
	var buf bytes.Buffer
	m := New(t.TempDir(), Console{Out: &buf, In: NewInput()})
	return m, &buf
}

func setAH(m *Machine, ah byte) { m.CPU.SetAH(ah) }

func zf(m *Machine) bool { return m.CPU.Flags&cpu.FlagZF != 0 }

func TestInt21PrintString(t *testing.T) {
	m, out := newConsoleMachine(t)
	c := m.CPU
	c.S[cpu.DS], c.R[cpu.DX] = 0x2000, 0x10
	m.writeBytes(0x2000, 0x10, []byte("Hello, world\r\n$junk"))
	setAH(m, 0x09)
	if !m.int21Console(0x09) {
		t.Fatal("09 not handled")
	}
	if got := out.String(); got != "Hello, world\r\n" {
		t.Fatalf("output = %q", got)
	}
	if got := m.Screen()[0]; got != "Hello, world" {
		t.Fatalf("screen row 0 = %q", got)
	}
}

func TestInt21WriteChar(t *testing.T) {
	m, out := newConsoleMachine(t)
	m.CPU.R[cpu.DX] = 'X'
	setAH(m, 0x02)
	m.int21Console(0x02)
	if out.String() != "X" {
		t.Fatalf("output = %q", out.String())
	}
}

func TestInt21DirectInput(t *testing.T) {
	m, out := newConsoleMachine(t)
	c := m.CPU
	c.R[cpu.DX] = 0x00FF
	setAH(m, 0x06)
	m.int21Console(0x06)
	if !zf(m) || c.AL() != 0 {
		t.Fatalf("empty: ZF=%v AL=%02X, want ZF=1 AL=0", zf(m), c.AL())
	}
	m.Console.In.Write([]byte("k"))
	setAH(m, 0x06)
	m.int21Console(0x06)
	if zf(m) || c.AL() != 'k' {
		t.Fatalf("with key: ZF=%v AL=%02X, want ZF=0 AL='k'", zf(m), c.AL())
	}
	if out.Len() != 0 {
		t.Fatalf("06 input echoed %q", out.String())
	}
	// Output form.
	c.R[cpu.DX] = 'Q'
	setAH(m, 0x06)
	m.int21Console(0x06)
	if out.String() != "Q" {
		t.Fatalf("06 output = %q", out.String())
	}
}

func TestInt21InputStatus(t *testing.T) {
	m, _ := newConsoleMachine(t)
	setAH(m, 0x0B)
	m.int21Console(0x0B)
	if m.CPU.AL() != 0 {
		t.Fatalf("AL=%02X with no input", m.CPU.AL())
	}
	m.Console.In.Write([]byte("a"))
	setAH(m, 0x0B)
	m.int21Console(0x0B)
	if m.CPU.AL() != 0xFF {
		t.Fatalf("AL=%02X with input", m.CPU.AL())
	}
}

func TestInt21ReadNoEchoRetries(t *testing.T) {
	m, out := newConsoleMachine(t)
	c := m.CPU
	c.IP = 0x100
	setAH(m, 0x08)
	m.int21Console(0x08)
	if c.IP != 0xFE {
		t.Fatalf("IP=%04X, want rewound to 00FE", c.IP)
	}
	m.Console.In.Write([]byte("z"))
	m.int21Console(0x08)
	if c.AL() != 'z' || out.Len() != 0 {
		t.Fatalf("AL=%02X out=%q", c.AL(), out.String())
	}
}

func TestInt21ReadEcho(t *testing.T) {
	m, out := newConsoleMachine(t)
	m.Console.In.Write([]byte("y"))
	setAH(m, 0x01)
	m.int21Console(0x01)
	if m.CPU.AL() != 'y' || out.String() != "y" {
		t.Fatalf("AL=%02X out=%q", m.CPU.AL(), out.String())
	}
}

func TestInt21FlushThenRead(t *testing.T) {
	m, _ := newConsoleMachine(t)
	c := m.CPU
	m.Console.In.Write([]byte("old"))
	c.IP = 0x100
	c.R[cpu.AX] = 0x0C08
	m.int21Console(0x0C)
	if c.IP != 0xFE || c.AH() != 0x08 {
		t.Fatalf("IP=%04X AH=%02X: want retry of AH=08", c.IP, c.AH())
	}
	m.Console.In.Write([]byte("n"))
	m.int21Console(c.AH())
	if c.AL() != 'n' {
		t.Fatalf("AL=%02X, want 'n' (type-ahead should be flushed)", c.AL())
	}
}

func TestInt21BufferedInput(t *testing.T) {
	m, out := newConsoleMachine(t)
	c := m.CPU
	c.S[cpu.DS], c.R[cpu.DX] = 0x2000, 0
	c.Write8(0x2000, 0, 6) // room for 5 chars + CR
	c.IP = 0x100
	m.Console.In.Write([]byte("ab\bcd"))
	setAH(m, 0x0A)
	m.int21Console(0x0A)
	if c.IP != 0xFE {
		t.Fatal("expected retry while line incomplete")
	}
	c.IP = 0x100
	m.Console.In.Write([]byte("efgh\r\n"))
	m.int21Console(0x0A)
	if c.IP != 0x100 {
		t.Fatal("unexpected retry after CR")
	}
	n := c.Read8(0x2000, 1)
	got := string(m.readBytes(0x2000, 2, int(n)+1))
	if got != "acdef\r" {
		t.Fatalf("buffer = %q (count %d)", got, n)
	}
	if want := "ab\b \bcdef\r\n"; out.String() != want {
		t.Fatalf("echo = %q, want %q", out.String(), want)
	}
	// The LF after CR must not leak into the next read.
	setAH(m, 0x0B)
	m.int21Console(0x0B)
	if c.AL() != 0 {
		t.Fatal("LF after CR leaked as a keystroke")
	}
}

func TestConsoleReadPartialLine(t *testing.T) {
	m, out := newConsoleMachine(t)
	m.Console.In.Write([]byte("hel"))
	if _, ready := m.consoleRead(128); ready {
		t.Fatal("ready before CR")
	}
	m.Console.In.Write([]byte("x\x7Flo\r"))
	data, ready := m.consoleRead(4)
	if !ready || string(data) != "hell" {
		t.Fatalf("first read = %q ready=%v", data, ready)
	}
	data, ready = m.consoleRead(128)
	if !ready || string(data) != "o\r\n" {
		t.Fatalf("second read = %q ready=%v", data, ready)
	}
	if want := "helx\b \blo\r\n"; out.String() != want {
		t.Fatalf("echo = %q, want %q", out.String(), want)
	}
	// Bare LF also ends a line.
	m.Console.In.Write([]byte("q\n"))
	data, ready = m.consoleRead(128)
	if !ready || string(data) != "q\r\n" {
		t.Fatalf("LF line = %q ready=%v", data, ready)
	}
}

func TestUnhandledConsoleFunction(t *testing.T) {
	m, _ := newConsoleMachine(t)
	if m.int21Console(0x3D) {
		t.Fatal("3D should not be a console function")
	}
}
