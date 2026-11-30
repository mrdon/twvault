package dos

import (
	"testing"
	"time"
)

func TestPITRate(t *testing.T) {
	m := New(t.TempDir(), Console{})
	if got := m.timerInterval(); got != time.Second/18 {
		t.Fatalf("default interval %v", got)
	}
	// QuickBASIC's music runtime: mode 3, lobyte/hibyte, divisor 0x0800.
	m.Out(0x43, 0x36, false)
	m.Out(0x40, 0x00, false)
	m.Out(0x40, 0x08, false)
	if got, want := m.timerInterval(), 1716*time.Microsecond; got.Round(time.Microsecond) != want {
		t.Errorf("interval %v, want %v", got, want)
	}
	// Restoring divisor 0 (65536) returns to the default rate.
	m.Out(0x43, 0x36, false)
	m.Out(0x40, 0x00, false)
	m.Out(0x40, 0x00, false)
	if got := m.timerInterval(); got != time.Second/18 {
		t.Errorf("restored interval %v", got)
	}
}

func TestPITReload(t *testing.T) {
	m := New(t.TempDir(), Console{In: NewInput()})
	// Without a control word the BIOS lo/hi mode applies.
	m.Out(0x40, 0x00, false)
	m.Out(0x40, 0x08, false)
	if m.pit.divisor != 0x0800 {
		t.Fatalf("reload %04X, want 0800", m.pit.divisor)
	}
	m.Out(0x43, 0x36, false) // channel 0, lo/hi, mode 3
	m.Out(0x40, 0x00, false)
	m.Out(0x40, 0x00, false)
	if m.pit.divisor != 0 || m.timerInterval() != time.Second/18 {
		t.Fatalf("reload %04X not restored", m.pit.divisor)
	}
	m.Out(0x43, 0xB6, false) // channel 2 (speaker) must not touch channel 0
	m.Out(0x42, 0x12, false)
	if m.pit.divisor != 0 {
		t.Fatalf("channel 2 write changed channel 0")
	}
}

// readPIT latches and reads channel 0 the way Borland C's delay() does.
func readPIT(m *Machine) uint16 {
	m.Out(0x43, 0x00, false)
	lo := m.In(0x40, false)
	hi := m.In(0x40, false)
	return hi<<8 | lo
}

func TestPITCountsDown(t *testing.T) {
	m := New(t.TempDir(), Console{})
	a := readPIT(m)
	time.Sleep(2 * time.Millisecond)
	b := readPIT(m)
	// About 2386 ticks elapse in 2ms; the counter falls (mod 65536).
	if d := a - b; d < 1000 || d > 30000 {
		t.Fatalf("counter went %d -> %d (delta %d)", a, b, d)
	}
	if v := m.In(0x41, false); v != 0 {
		t.Errorf("channel 1 read = %#x", v)
	}
}
