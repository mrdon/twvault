package dos

import (
	"strings"
	"testing"

	"github.com/mrdon/twvault/internal/cpu"
)

func teletypeString(m *Machine, s string) {
	for i := 0; i < len(s); i++ {
		m.CPU.R[cpu.AX] = 0x0E00 | uint16(s[i])
		m.int10()
	}
}

func TestInt10TeletypeUpdatesVideoMemory(t *testing.T) {
	m, out := newConsoleMachine(t)
	teletypeString(m, "Hi\r\nthere")
	c := m.CPU
	if c.Read8(0xB800, 0) != 'H' || c.Read8(0xB800, 2) != 'i' || c.Read8(0xB800, 1) != 0x07 {
		t.Fatal("B800 not updated")
	}
	if c.Read8(0xB800, 160) != 't' {
		t.Fatal("second row not at B800:00A0")
	}
	scr := m.Screen()
	if scr[0] != "Hi" || scr[1] != "there" {
		t.Fatalf("screen = %q", scr[:2])
	}
	c.R[cpu.AX] = 0x0300
	m.int10()
	if c.Reg8(6) != 1 || c.Reg8(2) != 5 {
		t.Fatalf("cursor = %d,%d want 1,5", c.Reg8(6), c.Reg8(2))
	}
	if out.Len() != 0 {
		t.Fatalf("local-only mode forwarded %q", out.String())
	}
}

func TestInt10ScrollAtBottom(t *testing.T) {
	m, _ := newConsoleMachine(t)
	for i := 0; i < 25; i++ {
		teletypeString(m, string(rune('A'+i))+"\r\n")
	}
	scr := m.Screen()
	if scr[0] != "B" || scr[23] != "Y" || scr[24] != "" {
		t.Fatalf("after scroll: top=%q row23=%q row24=%q", scr[0], scr[23], scr[24])
	}
}

func TestInt10WriteCharAttrAndRead(t *testing.T) {
	m, _ := newConsoleMachine(t)
	c := m.CPU
	c.R[cpu.AX], c.R[cpu.BX], c.R[cpu.DX] = 0x0200, 0, 0x0203 // row 2 col 3
	m.int10()
	c.R[cpu.AX], c.R[cpu.BX], c.R[cpu.CX] = 0x0900|'*', 0x001E, 3
	m.int10()
	if got := m.Screen()[2]; got != "   ***" {
		t.Fatalf("row 2 = %q", got)
	}
	c.R[cpu.AX] = 0x0800
	m.int10()
	if c.AL() != '*' || c.AH() != 0x1E {
		t.Fatalf("read char/attr = %02X/%02X", c.AL(), c.AH())
	}
}

func TestScreenSeesDirectVideoWrites(t *testing.T) {
	m, _ := newConsoleMachine(t)
	m.CPU.Write8(0xB800, 160*3, 'D')
	m.CPU.Write8(0xB800, 160*3+1, 0x07)
	if got := m.Screen()[3]; got != "D" {
		t.Fatalf("row 3 = %q", got)
	}
}

func TestVideoForwardANSI(t *testing.T) {
	m, out := newConsoleMachine(t)
	m.SetVideoMode(VideoForward)
	c := m.CPU
	// Clear screen via scroll AL=0, attr 1Fh (bright white on blue).
	c.R[cpu.AX], c.R[cpu.BX], c.R[cpu.CX], c.R[cpu.DX] = 0x0600, 0x1F00, 0, 0x184F
	m.int10()
	// Position at row 4 col 9 and write a char with attr 0x0C (bright red).
	c.R[cpu.AX], c.R[cpu.BX], c.R[cpu.DX] = 0x0200, 0, 0x0409
	m.int10()
	c.R[cpu.AX], c.R[cpu.BX], c.R[cpu.CX] = 0x0900|'X', 0x000C, 1
	m.int10()
	got := out.String()
	for _, want := range []string{
		"\x1b[0;1;37;44m\x1b[2J", // SGR for 1Fh then clear
		"\x1b[5;10H",             // cursor move
		"\x1b[0;1;31;40mX",       // SGR for 0Ch then the char
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("output %q missing %q", got, want)
		}
	}
	// Teletype after the 09 (cursor didn't move) first steps back over
	// the X, then writes Y over it.
	out.Reset()
	teletypeString(m, "Y")
	if got := out.String(); got != "\bY" {
		t.Fatalf("teletype output = %q", got)
	}
}

func TestDOSOutputANSIRendersToScreen(t *testing.T) {
	m, _ := newConsoleMachine(t)
	m.consoleWrite([]byte("\x1b[2J\x1b[3;5H\x1b[1;33mHi\x1b[0m!"))
	if got := m.Screen()[2]; got != "    Hi!" {
		t.Fatalf("row 2 = %q", got)
	}
	if _, a := m.cell(2, 4); a != 0x0E {
		t.Fatalf("attr = %02X, want 0E", a)
	}
	if _, a := m.cell(2, 6); a != 0x07 {
		t.Fatalf("attr after reset = %02X, want 07", a)
	}
}

func TestInt10Info(t *testing.T) {
	m, _ := newConsoleMachine(t)
	c := m.CPU
	c.R[cpu.AX] = 0x0F00
	m.int10()
	if c.AL() != 3 || c.AH() != 80 || c.Reg8(7) != 0 {
		t.Fatalf("0F: AX=%04X BX=%04X", c.R[cpu.AX], c.R[cpu.BX])
	}
	c.R[cpu.AX], c.R[cpu.BX] = 0x1130, 0
	m.int10()
	if c.Reg8(2) != 24 || c.R[cpu.CX] != 16 {
		t.Fatalf("1130: DL=%d CX=%d", c.Reg8(2), c.R[cpu.CX])
	}
	c.R[cpu.AX], c.R[cpu.BX] = 0x1200, 0x0010
	m.int10()
	if c.Reg8(7) != 0 || c.Reg8(3) != 3 {
		t.Fatalf("12/10: BX=%04X", c.R[cpu.BX])
	}
	c.R[cpu.AX] = 0x1A00
	m.int10()
	if c.AL() != 0x1A || c.Reg8(3) != 0x08 {
		t.Fatalf("1A: AX=%04X BX=%04X", c.R[cpu.AX], c.R[cpu.BX])
	}
}
