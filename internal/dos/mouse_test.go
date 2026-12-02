package dos

import (
	"bytes"
	"strings"
	"testing"

	"github.com/mrdon/twvault/internal/cpu"
)

// SGR mouse reports decode to cells and held buttons, apart from keys,
// and survive being split across reads.
func TestKeyDecoderMouse(t *testing.T) {
	var d KeyDecoder
	keys := d.Feed([]byte("a\x1b[<0;10;5Mb\x1b[<32;12;"))
	keys = append(keys, d.Feed([]byte("6M\x1b[<0;12;6m\x1b[<2;1;1M"))...)
	if len(keys) != 2 || byte(keys[0]) != 'a' || byte(keys[1]) != 'b' {
		t.Fatalf("keys = %#v, want a b", keys)
	}
	want := []MouseEvent{
		{Col: 9, Row: 4, Buttons: 1},  // left press
		{Col: 11, Row: 5, Buttons: 1}, // drag
		{Col: 11, Row: 5, Buttons: 0}, // release
		{Col: 0, Row: 0, Buttons: 2},  // right press
	}
	got := d.TakeMouse()
	if len(got) != len(want) {
		t.Fatalf("mouse = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("mouse[%d] = %+v, want %+v", i, got[i], want[i])
		}
	}
	if d.Pending() {
		t.Error("decoder still holds bytes")
	}
}

// The driver installs only on the local screen, reports what the
// terminal sent, counts presses and draws its cursor into video memory.
func TestMouseDriver(t *testing.T) {
	kbd := NewInput()
	var screen bytes.Buffer
	m := New(t.TempDir(), Console{In: NewInput()})
	m.AttachLocalScreen(&screen)
	m.local.In = kbd
	c := m.CPU
	call := func(ax, bx, cx, dx uint16) {
		c.R[cpu.AX], c.R[cpu.BX], c.R[cpu.CX], c.R[cpu.DX] = ax, bx, cx, dx
		m.int33()
	}

	call(0, 0, 0, 0)
	if c.R[cpu.AX] != 0xFFFF || c.R[cpu.BX] != 2 {
		t.Fatalf("reset: ax=%#x bx=%d, want ffff 2", c.R[cpu.AX], c.R[cpu.BX])
	}
	m.scrapeFlush()
	if !strings.Contains(screen.String(), mouseReportOn) {
		t.Error("reset did not turn on terminal mouse reporting")
	}

	at := cpu.Linear(scrSeg, 0) + uint32(4*scrCols+9)*2
	c.Mem[at], c.Mem[at+1] = 'X', 0x07
	call(1, 0, 0, 0) // show
	kbd.WriteMouse(MouseEvent{Col: 9, Row: 4, Buttons: 1})
	call(3, 0, 0, 0)
	if c.R[cpu.BX] != 1 || c.R[cpu.CX] != 72 || c.R[cpu.DX] != 32 {
		t.Fatalf("position: bx=%d cx=%d dx=%d, want 1 72 32", c.R[cpu.BX], c.R[cpu.CX], c.R[cpu.DX])
	}
	if c.Mem[at] != 'X' || c.Mem[at+1] != 0x70 {
		t.Errorf("cursor cell = %q %#x, want X 0x70 (inverted)", c.Mem[at], c.Mem[at+1])
	}
	call(5, 0, 0, 0)
	if c.R[cpu.BX] != 1 || c.R[cpu.CX] != 72 {
		t.Errorf("press count: bx=%d cx=%d, want 1 72", c.R[cpu.BX], c.R[cpu.CX])
	}
	call(5, 0, 0, 0)
	if c.R[cpu.BX] != 0 {
		t.Errorf("press count not cleared: %d", c.R[cpu.BX])
	}
	call(2, 0, 0, 0) // hide
	if c.Mem[at+1] != 0x07 {
		t.Errorf("hiding left attribute %#x, want 0x07", c.Mem[at+1])
	}

	door := New(t.TempDir(), Console{In: NewInput()})
	door.CPU.R[cpu.AX] = 0
	door.int33()
	if door.CPU.R[cpu.AX] != 0 {
		t.Error("a door's connection has a mouse")
	}
}
