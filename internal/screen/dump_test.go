package screen

import "testing"

// A dumped screen, drawn on a new one, gives the same cells, colours and
// cursor.
func TestDump(t *testing.T) {
	a := New(Width, Height)
	a.Write([]byte("\x1b[2J\x1b[1;33mSector  : \x1b[0;32m83\r\n\x1b[44mCommand [TL=00:00:00]:\xb0\xdb "))
	b := New(Width, Height)
	b.Write([]byte("junk to be cleared\r\n"))
	b.Write(a.Dump())
	for y := 0; y < Height; y++ {
		for x := 0; x < Width; x++ {
			if y == Height-1 && x == Width-1 {
				continue
			}
			ra, aa := a.Cell(x, y)
			rb, ab := b.Cell(x, y)
			if ra != rb || aa != ab {
				t.Fatalf("cell %d,%d: %q/%#x, want %q/%#x", x, y, rb, ab, ra, aa)
			}
		}
	}
	if ar, ac := a.Cursor(); true {
		if br, bc := b.Cursor(); ar != br || ac != bc {
			t.Errorf("cursor %d,%d, want %d,%d", br, bc, ar, ac)
		}
	}
	if a.pen != b.pen {
		t.Errorf("pen %+v, want %+v", b.pen, a.pen)
	}
}
