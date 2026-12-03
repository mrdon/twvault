package screen

import "testing"

func TestColours(t *testing.T) {
	s := New(Width, Height)
	s.Write([]byte("a\x1b[1;33;44mb\x1b[0;7mc"))
	for i, want := range []uint8{0x07, 0x1e, 0x70} {
		if _, a := s.Cell(i, 0); a != want {
			t.Errorf("cell %d attr %#x, want %#x", i, a, want)
		}
	}
	s.Write([]byte("\x1b[0;31;42m\x1b[2Jd"))
	if r, a := s.Cell(0, 0); r != 'd' || a != 0x24 { // red on green
		t.Errorf("after ESC[2J: %q %#x", r, a)
	}
	if _, a := s.Cell(5, 3); a != 0x24 {
		t.Errorf("cleared cell %#x, want the pen's colours", a)
	}
}
