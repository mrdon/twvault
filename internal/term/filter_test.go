package term

import (
	"strings"
	"testing"
)

func TestCP437Decoding(t *testing.T) {
	f := NewFilter()
	got := string(f.Write([]byte{0xC9, 0xCD, 0xBB, 0xDB}))
	if got != "╔═╗█" {
		t.Fatalf("got %q", got)
	}
}

func TestBoldBecomesBrightColor(t *testing.T) {
	f := NewFilter()
	got := string(f.Write([]byte("\x1b[1;33mX")))
	if !strings.Contains(got, "38;2;255;255;85") { // bright yellow
		t.Fatalf("got %q", got)
	}
	if strings.Contains(got, "[1;") || strings.Contains(got, ";1m") {
		t.Fatalf("bold attribute leaked: %q", got)
	}
}

func TestPlainYellowIsBrown(t *testing.T) {
	f := NewFilter()
	got := string(f.Write([]byte("\x1b[33mX")))
	if !strings.Contains(got, "38;2;170;85;0") {
		t.Fatalf("got %q", got)
	}
}

func TestClearScreenHomes(t *testing.T) {
	f := NewFilter()
	got := string(f.Write([]byte("abc\x1b[2J")))
	if !strings.HasSuffix(got, "\x1b[2J\x1b[H") {
		t.Fatalf("got %q", got)
	}
}

func TestWrapAtColumn80(t *testing.T) {
	f := NewFilter()
	got := string(f.Write([]byte(strings.Repeat("x", 81))))
	want := strings.Repeat("x", 80) + "\r\nx"
	if got != want {
		t.Fatalf("got %q", got)
	}
}

func TestEscapeSplitAcrossReads(t *testing.T) {
	f := NewFilter()
	a := string(f.Write([]byte("\x1b[1")))
	b := string(f.Write([]byte(";31mZ")))
	if a != "" || !strings.HasSuffix(b, "mZ") || !strings.Contains(b, "255;85;85") {
		t.Fatalf("got %q / %q", a, b)
	}
}

func TestCursorMovesAreClamped(t *testing.T) {
	cases := []struct{ in, want string }{
		{"\x1b[255C", "\x1b[79C"},       // "jump to right edge" idiom
		{"abc\x1b[255D", "abc\x1b[3D"},  // can't move left past column 0
		{"\x1b[79C\x1b[5C", "\x1b[79C"}, // already at edge: no-op
		{"\x1b[3;200H", "\x1b[3;80H"},   // column clamped, row kept
		{"\x1b[H", "\x1b[1;1H"},         // defaults
		{"\x1b[255Cx", "\x1b[79Cx\r\n"}, // wrap triggers at the real edge
	}
	for _, c := range cases {
		if got := string(NewFilter().Write([]byte(c.in))); got != c.want {
			t.Errorf("%q: got %q, want %q", c.in, got, c.want)
		}
	}
}

func TestTwoByteEscapesAreSwallowed(t *testing.T) {
	if got := string(NewFilter().Write([]byte("a\x1b(Bb"))); got != "ab" {
		t.Fatalf("got %q", got)
	}
}

func TestFilterReviewCases(t *testing.T) {
	green := NewFilter()
	green.Write([]byte("\x1b[32m"))
	greenSGR := green.sgrString()

	cases := []struct {
		name, in, want string
	}{
		{"restore reasserts colors", "\x1b[32m\x1b[u", greenSGR + "\x1b[u" + greenSGR},
		{"DECRC reasserts colors", "\x1b[32m\x1b8", greenSGR + "\x1b8" + greenSGR},
		{"ESC interrupts CSI", "\x1b[1;3\x1b[0mX", NewFilter().sgrString() + "X"},
		{"ESC ESC [ is one escape", "\x1b\x1b[0mX", NewFilter().sgrString() + "X"},
		{"CAN aborts CSI", "\x1b[12\x18X", "X"},
		// The CR takes effect immediately; the digits keep accumulating (as in
		// xterm), so the params become "131", which is ignored.
		{"CR inside CSI still applies", "ab\x1b[1\r31mX", "ab\r" + NewFilter().sgrString() + "X"},
		{"tab becomes cursor move", "ab\tc", "ab\x1b[6Cc"},
		{"tab near edge stops at col 80", strings.Repeat("x", 75) + "\t", strings.Repeat("x", 75) + "\x1b[4C"},
		{"private modes dropped", "\x1b[?25lX\x1b[=7hY", "XY"},
		{"backspace at col 0 dropped", "\b", ""},
	}
	for _, c := range cases {
		if got := string(NewFilter().Write([]byte(c.in))); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestExtendedColorArgsSkipped(t *testing.T) {
	for _, in := range []string{"\x1b[38;5;196m", "\x1b[38;2;1;2;3m", "\x1b[48;5;1m"} {
		f := NewFilter()
		f.Write([]byte(in))
		if f.cur != defaultAttrs {
			t.Errorf("%q changed attrs to %+v", in, f.cur)
		}
	}
	f := NewFilter()
	f.Write([]byte("\x1b[38;5;196;31m"))
	if f.cur.fg != 1 || f.cur.blink {
		t.Errorf("params after extended color: %+v", f.cur)
	}
}

func TestConceal(t *testing.T) {
	f := NewFilter()
	got := string(f.Write([]byte("\x1b[8m")))
	if !strings.Contains(got, "38;2;0;0;0;48;2;0;0;0m") {
		t.Fatalf("got %q", got)
	}
}
