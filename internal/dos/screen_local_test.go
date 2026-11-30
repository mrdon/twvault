package dos

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/mrdon/twvault/internal/cpu"
	"github.com/mrdon/twvault/internal/term"
)

func newLocalScreen(t *testing.T) (*Machine, *bytes.Buffer) {
	t.Helper()
	var out bytes.Buffer
	m := New(t.TempDir(), Console{Out: &out, In: NewInput()})
	m.AttachLocalScreen(&out)
	return m, &out
}

func TestLocalScreenFirstFrame(t *testing.T) {
	m, out := newLocalScreen(t)
	m.setCell(0, 0, 'A', 0x1F)
	m.scrapeFlush()
	got := out.String()
	want := "\x1b[1;25r" + cellSGR(defAttr, false) + "\x1b[2J\x1b[H" + cellSGR(0x1F, false) + "A"
	if !strings.HasPrefix(got, want) {
		t.Fatalf("first frame = %q, want prefix %q", got, want)
	}
}

func TestLocalScreenMinimalDiff(t *testing.T) {
	m, out := newLocalScreen(t)
	m.scrapeFlush()
	out.Reset()
	m.setCell(10, 5, 0xC9, 0x1E) // ╔ yellow on blue
	m.setCell(10, 6, 0xCD, 0x1E) // ═
	m.setCursor(0, 0)
	m.scrapeFlush()
	want := "\x1b[11;6H" + cellSGR(0x1E, false) + "╔═" + "\x1b[1;1H"
	if got := out.String(); got != want {
		t.Fatalf("diff = %q, want %q", got, want)
	}
	out.Reset()
	m.setCell(10, 6, 0xCD, 0x1E) // unchanged
	m.scrapeFlush()
	if out.Len() != 0 {
		t.Fatalf("no-op flush sent %q", out.String())
	}
}

func TestLocalScreenControlGlyphs(t *testing.T) {
	m, out := newLocalScreen(t)
	m.scrapeFlush()
	out.Reset()
	for i, ch := range []byte{0x01, 0x10, 0x18, 0x1B, 0x07, 0x7F} {
		m.setCell(0, i, ch, defAttr)
	}
	m.scrapeFlush()
	if got := out.String(); !strings.Contains(got, "☺►↑←•⌂") {
		t.Fatalf("glyphs = %q", got)
	}
}

func TestCellSGR(t *testing.T) {
	tests := []struct {
		a      byte
		bright bool
		want   string
	}{
		{0x07, false, term.CellSGR(7, 0, false)},
		{0x1F, false, term.CellSGR(15, 1, false)},
		{0x9E, false, term.CellSGR(14, 1, true)}, // blinking yellow on blue
		{0x9E, true, term.CellSGR(14, 9, false)}, // bright blue background
	}
	for _, tt := range tests {
		if got := cellSGR(tt.a, tt.bright); got != tt.want {
			t.Errorf("cellSGR(%02X, %v) = %q, want %q", tt.a, tt.bright, got, tt.want)
		}
	}
	if got := term.CellSGR(14, 1, false); got != "\x1b[0;38;2;255;255;85;48;2;0;0;170m" {
		t.Errorf("yellow on blue = %q", got)
	}
}

func TestLocalScreenBlinkToggleRepaints(t *testing.T) {
	m, out := newLocalScreen(t)
	m.setCell(0, 0, 'X', 0x9E)
	m.scrapeFlush()
	out.Reset()
	m.CPU.R[cpu.AX], m.CPU.R[cpu.BX] = 0x1003, 0x0000 // blink off
	m.int10()
	m.scrapeFlush()
	if got := out.String(); !strings.Contains(got, "\x1b[2J") || !strings.Contains(got, cellSGR(0x9E, true)+"X") {
		t.Fatalf("after blink off = %q, want a repaint with bright background", got)
	}
}

func TestLocalScreenCursorVisibility(t *testing.T) {
	m, out := newLocalScreen(t)
	m.scrapeFlush()
	if !strings.Contains(out.String(), "\x1b[?25h") {
		t.Fatalf("first frame doesn't show the cursor: %q", out.String())
	}
	out.Reset()
	m.CPU.R[cpu.AX], m.CPU.R[cpu.CX] = 0x0100, 0x0F00 // start > end: hidden
	m.int10()
	m.scrapeFlush()
	if got := out.String(); got != "\x1b[?25l" {
		t.Fatalf("hide = %q", got)
	}
	out.Reset()
	m.CPU.R[cpu.AX], m.CPU.R[cpu.CX] = 0x0100, 0x0607
	m.int10()
	m.scrapeFlush()
	if got := out.String(); got != "\x1b[?25h" {
		t.Fatalf("show = %q", got)
	}
}

func TestLocalScreenRepaint(t *testing.T) {
	m, out := newLocalScreen(t)
	m.setCell(3, 3, 'Z', defAttr)
	m.scrapeFlush()
	out.Reset()
	m.Repaint()
	m.scrapeFlush()
	if got := out.String(); !strings.Contains(got, "\x1b[2J") || !strings.Contains(got, "Z") {
		t.Fatalf("repaint = %q", got)
	}
}

func TestLocalScreenConsoleOutputGoesToScreenOnly(t *testing.T) {
	m, out := newLocalScreen(t)
	m.consoleWrite([]byte("\x1b[1;33mHi"))
	if out.Len() != 0 {
		t.Fatalf("console output sent raw: %q", out.String())
	}
	m.scrapeFlush()
	if got := out.String(); !strings.Contains(got, cellSGR(0x0E, false)+"Hi") {
		t.Fatalf("frame = %q", got)
	}
}

func TestStopEndsRun(t *testing.T) {
	m, _ := newLocalScreen(t)
	// An endless loop: JMP $ at the load address.
	c := m.CPU
	c.S[cpu.CS], c.IP = 0x2000, 0
	c.Write8(0x2000, 0, 0xEB)
	c.Write8(0x2000, 1, 0xFE)
	m.Stop()
	if err := m.Run(); !errors.Is(err, ErrStopped) {
		t.Fatalf("Run = %v, want ErrStopped", err)
	}
}
