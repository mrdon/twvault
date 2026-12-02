package dos

import (
	"bytes"
	"testing"
)

// A terminal's modem line connects when the program raises DTR, delivers
// received bytes at line speed, and holds them while RTS is down.
func TestModemLine(t *testing.T) {
	line, kbd := NewInput(), NewInput()
	var sent bytes.Buffer
	m := New(t.TempDir(), Console{Out: &sent, In: line})
	connects := 0
	m.AttachTerminal(&bytes.Buffer{}, kbd, 2, func() { connects++ })
	base := uint16(com2Base)
	if got := m.CPU.Read16(0x40, 0x02); got != base {
		t.Fatalf("BIOS COM2 entry = %#x, want %#x", got, base)
	}

	m.uartOut(base+4, 0x09) // DTR, OUT2: RTS still down
	m.uartOut(base+4, 0x09)
	if connects != 1 {
		t.Fatalf("connect called %d times, want 1", connects)
	}
	line.Write([]byte("ab"))
	if m.uartIn(base+5)&1 != 0 {
		t.Fatal("data delivered while RTS is down")
	}
	m.uartOut(base+4, 0x0B) // raise RTS
	if m.uartIn(base+5)&1 == 0 || m.uartIn(base) != 'a' {
		t.Fatal("first byte not delivered once RTS is up")
	}
	if m.uartIn(base+5)&1 != 0 {
		t.Fatal("second byte arrived with no line time in between")
	}
	m.CPU.Cycles += rxGap
	if m.uartIn(base+5)&1 == 0 || m.uartIn(base) != 'b' {
		t.Fatal("second byte not delivered after a byte's line time")
	}

	m.uartOut(base, 'x')
	if sent.String() != "x" {
		t.Fatalf("transmitted %q, want %q", sent.String(), "x")
	}
}
