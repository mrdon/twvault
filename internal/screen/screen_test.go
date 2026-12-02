package screen

import (
	"slices"
	"testing"
)

func render(w, h int, parts ...string) *Screen {
	s := New(w, h)
	for _, p := range parts {
		s.Write([]byte(p))
	}
	return s
}

func TestLinesAndCursor(t *testing.T) {
	s := render(20, 5, "hello\r\nworld  \r\n", "Command? ")
	if got := s.Lines(); !slices.Equal(got, []string{"hello", "world", "Command?"}) {
		t.Errorf("Lines = %q", got)
	}
	if r, c := s.Cursor(); r != 2 || c != 9 {
		t.Errorf("Cursor = %d,%d", r, c)
	}
	if got := s.CursorLine(); got != "Command?" {
		t.Errorf("CursorLine = %q", got)
	}
}

func TestPositioning(t *testing.T) {
	// Text drawn out of order, as the 1.03d Terra screen does, renders
	// where it was put; an escape split across writes still parses.
	s := render(20, 5, "\x1b[2J\x1b[3;5Hthird", "\x1b[1", ";1Hfirst\x1b[K\x1b[2;3Hx\x1b[s\x1b[5;1Hlast\x1b[uy")
	want := []string{"first", "  xy", "    third", "", "last"}
	if got := s.Lines(); !slices.Equal(got, want) {
		t.Errorf("Lines = %q, want %q", got, want)
	}
}

func TestEraseAndBackspace(t *testing.T) {
	s := render(20, 3, "abcdef\b\b\x1b[K!", "\r\nxyz\x1b[1;3H\x1b[J")
	if got := s.Lines(); !slices.Equal(got, []string{"ab"}) {
		t.Errorf("Lines = %q", got)
	}
}

func TestWrapAndScroll(t *testing.T) {
	s := render(4, 3, "abcdefgh\r\n1\r\n2\r\n3")
	if got := s.Lines(); !slices.Equal(got, []string{"1", "2", "3"}) {
		t.Errorf("Lines = %q", got)
	}
	s = render(4, 3, "abcdef")
	if got := s.Lines(); !slices.Equal(got, []string{"abcd", "ef"}) {
		t.Errorf("wrapped Lines = %q", got)
	}
}

func TestCP437(t *testing.T) {
	s := render(10, 2, "\xdb\xdb \xb0")
	if got := s.Line(0); got != "██ ░" {
		t.Errorf("Line = %q", got)
	}
}
