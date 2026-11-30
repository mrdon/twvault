package dos

import (
	"slices"
	"testing"

	"github.com/mrdon/twvault/internal/cpu"
)

func TestKeyDecoderSequences(t *testing.T) {
	tests := []struct {
		in   string
		want []uint16
	}{
		{"\r", []uint16{KeyEnter}},
		{"\x7f", []uint16{KeyBackspace}},
		{"\b", []uint16{KeyBackspace}},
		{"\t", []uint16{KeyTab}},
		{"\x1b[Z", []uint16{KeyShiftTab}},
		{"aA1!", []uint16{0x1E61, 0x1E41, 0x0231, 0x0221}},
		{"q ", []uint16{0x1071, 0x3920}},
		{"\x01\x18", []uint16{0x1E01, 0x2D18}}, // Ctrl-A, Ctrl-X
		{"\x1b[A\x1b[B\x1b[C\x1b[D", []uint16{KeyUp, KeyDown, KeyRight, KeyLeft}},
		{"\x1bOA\x1bOD", []uint16{KeyUp, KeyLeft}},
		{"\x1b[H\x1b[F\x1bOH\x1bOF", []uint16{KeyHome, KeyEnd, KeyHome, KeyEnd}},
		{"\x1b[1~\x1b[4~\x1b[7~\x1b[8~", []uint16{KeyHome, KeyEnd, KeyHome, KeyEnd}},
		{"\x1b[5~\x1b[6~\x1b[2~\x1b[3~", []uint16{KeyPgUp, KeyPgDn, KeyIns, KeyDel}},
		{"\x1bOP\x1bOQ\x1bOR\x1bOS", []uint16{0x3B00, 0x3C00, 0x3D00, 0x3E00}},
		{"\x1b[11~\x1b[15~\x1b[17~\x1b[21~", []uint16{0x3B00, 0x3F00, 0x4000, 0x4400}},
		{"\x1b[23~\x1b[24~", []uint16{0x8500, 0x8600}},
		{"\x1b[[A\x1b[[E", []uint16{0x3B00, 0x3F00}}, // Linux console
		{"\x1b[1;5A\x1b[1;5D\x1b[1;3B", []uint16{0x8D00, 0x7300, 0xA000}},
		{"\x1b[5;5~\x1b[1;5H", []uint16{0x8400, 0x7700}}, // Ctrl-PgUp, Ctrl-Home
		{"\x1b[1;2P\x1b[15;5~\x1b[21;3~", []uint16{0x5400, 0x6200, 0x7100}},
		{"\x1bx\x1bS\x1b1\x1b0", []uint16{0x2D00, 0x1F00, 0x7800, 0x8100}}, // Alt keys
		{"\x1b\x1b[A", []uint16{KeyEsc, KeyUp}},
		{"\x1b[99~x", []uint16{0x2D78}},  // unknown sequence swallowed
		{"░é", []uint16{0x00B0, 0x0082}}, // UTF-8 typed text becomes CP437
	}
	for _, tt := range tests {
		var d KeyDecoder
		got := append(d.Feed([]byte(tt.in)), d.Flush()...)
		if !slices.Equal(got, tt.want) {
			t.Errorf("%q: got %04X, want %04X", tt.in, got, tt.want)
		}
	}
}

func TestKeyDecoderSplitSequences(t *testing.T) {
	var d KeyDecoder
	if got := d.Feed([]byte("\x1b")); len(got) != 0 || !d.Pending() {
		t.Fatalf("lone ESC decoded early: %04X", got)
	}
	if got := d.Feed([]byte("[")); len(got) != 0 {
		t.Fatalf("ESC [ decoded early: %04X", got)
	}
	if got := d.Feed([]byte("1")); len(got) != 0 {
		t.Fatalf("ESC [ 1 decoded early: %04X", got)
	}
	if got := d.Feed([]byte("5~x")); !slices.Equal(got, []uint16{0x3F00, 0x2D78}) {
		t.Fatalf("F5 + x = %04X", got)
	}
	if d.Pending() {
		t.Fatal("still pending")
	}
	// A UTF-8 character split across reads.
	if got := d.Feed([]byte{0xE2}); len(got) != 0 {
		t.Fatalf("partial UTF-8 decoded: %04X", got)
	}
	if got := d.Feed([]byte{0x96, 0x91}); !slices.Equal(got, []uint16{0x00B0}) {
		t.Fatalf("UTF-8 = %04X", got)
	}
}

func TestKeyDecoderFlushLoneEsc(t *testing.T) {
	var d KeyDecoder
	d.Feed([]byte("\x1b"))
	if got := d.Flush(); !slices.Equal(got, []uint16{KeyEsc}) {
		t.Fatalf("flush = %04X, want Esc", got)
	}
	d.Feed([]byte("\x1b["))
	if got := d.Flush(); !slices.Equal(got, []uint16{0x1A00}) { // Alt-[
		t.Fatalf("flush ESC [ = %04X", got)
	}
}

func TestInt16ReturnsScanCodes(t *testing.T) {
	m, _ := newConsoleMachine(t)
	c := m.CPU
	m.Console.In.WriteKeys(KeyUp, 0x1E61)
	m.Console.In.Write([]byte("\r"))
	c.SetAH(0x01)
	m.int16()
	if zf(m) || c.R[cpu.AX] != KeyUp {
		t.Fatalf("peek: ZF=%v AX=%04X, want %04X", zf(m), c.R[cpu.AX], KeyUp)
	}
	for _, want := range []uint16{KeyUp, 0x1E61, KeyEnter} {
		c.SetAH(0x10)
		m.int16()
		if c.R[cpu.AX] != want {
			t.Fatalf("read AX=%04X, want %04X", c.R[cpu.AX], want)
		}
	}
	// AH=00 reports grey-key E0 prefixes as 00.
	m.Console.In.WriteKeys(0x48E0)
	c.SetAH(0x00)
	m.int16()
	if c.R[cpu.AX] != 0x4800 {
		t.Fatalf("AH=00 grey up = %04X", c.R[cpu.AX])
	}
}

func TestDOSReadsExtendedKeyAsZeroThenScan(t *testing.T) {
	m, _ := newConsoleMachine(t)
	c := m.CPU
	m.Console.In.WriteKeys(0x3B00, 0x1E61) // F1, 'a'
	for _, want := range []byte{0x00, 0x3B, 'a'} {
		c.SetAH(0x07)
		m.int21Console(0x07)
		if c.AL() != want {
			t.Fatalf("AH=07 AL=%02X, want %02X", c.AL(), want)
		}
	}
	m.Console.In.WriteKeys(KeyDel)
	for _, want := range []byte{0x00, 0x53} {
		c.R[cpu.DX] = 0x00FF
		c.SetAH(0x06)
		m.int21Console(0x06)
		if zf(m) || c.AL() != want {
			t.Fatalf("AH=06 ZF=%v AL=%02X, want %02X", zf(m), c.AL(), want)
		}
	}
	// The BIOS sees the half-read key as its scan code.
	m.Console.In.WriteKeys(KeyLeft)
	c.SetAH(0x08)
	m.int21Console(0x08)
	c.SetAH(0x00)
	m.int16()
	if c.R[cpu.AX] != KeyLeft {
		t.Fatalf("BIOS after DOS 0 = %04X", c.R[cpu.AX])
	}
}

func TestLineInputIgnoresExtendedKeys(t *testing.T) {
	m, _ := newConsoleMachine(t)
	c := m.CPU
	const seg = 0x2000
	c.S[cpu.DS], c.R[cpu.DX] = seg, 0
	c.Write8(seg, 0, 10)
	m.Console.In.WriteKeys(0x1E61, KeyUp, 0x3062, KeyEnter) // a, Up, b, Enter
	c.SetAH(0x0A)
	m.int21Console(0x0A)
	if n := c.Read8(seg, 1); n != 2 || string(m.readBytes(seg, 2, 2)) != "ab" {
		t.Fatalf("line = %q", m.readBytes(seg, 2, int(n)))
	}
}

func TestKeyWordPlainBytes(t *testing.T) {
	for b, want := range map[byte]uint16{'a': 0x0061, '\r': KeyEnter, 0x08: KeyBackspace, 0x1B: KeyEsc, '\t': KeyTab, 0x7F: 0x007F} {
		if got := keyWord(b); got != want {
			t.Errorf("keyWord(%02X) = %04X, want %04X", b, got, want)
		}
	}
}
