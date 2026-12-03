package screen

import (
	"bytes"
	"fmt"

	"golang.org/x/text/encoding/charmap"
)

// vgaToANSI maps a VGA colour (0-7) to its ANSI index (30-37 order).
var vgaToANSI = [8]int{0, 4, 2, 6, 1, 5, 3, 7}

// Dump returns CP437 bytes with ANSI escapes that draw the screen as it
// is now, colours and cursor included, on a cleared 80x25 terminal. It
// lets a viewer start part way through a session from the screen alone,
// without the output that led to it.
func (s *Screen) Dump() []byte {
	var b bytes.Buffer
	enc := charmap.CodePage437.NewEncoder()
	b.WriteString("\x1b[0m\x1b[2J")
	last := -1
	for y := 0; y < s.h; y++ {
		fmt.Fprintf(&b, "\x1b[%d;1H", y+1)
		end := s.w
		if y == s.h-1 {
			end-- // writing the last cell would scroll the screen
		}
		for x := 0; x < end; x++ {
			r, a := s.Cell(x, y)
			if int(a) != last {
				bold := 22
				if a&8 != 0 {
					bold = 1
				}
				fmt.Fprintf(&b, "\x1b[0;%d;%d;%dm", bold, 30+vgaToANSI[a&7], 40+vgaToANSI[a>>4&7])
				last = int(a)
			}
			c, err := enc.Bytes([]byte(string(r)))
			if err != nil || len(c) != 1 {
				c = []byte{' '}
			}
			b.Write(c)
		}
	}
	row, col := s.Cursor()
	fmt.Fprintf(&b, "\x1b[%d;%dH\x1b[0;%d;%d", row+1, col+1, 30+s.pen.fg, 40+s.pen.bg)
	// The colours the program set last: text it writes next uses them.
	for _, on := range []struct {
		set  bool
		code int
	}{{s.pen.bold, 1}, {s.pen.rev, 7}, {s.pen.conceal, 8}} {
		if on.set {
			fmt.Fprintf(&b, ";%d", on.code)
		}
	}
	b.WriteByte('m')
	return b.Bytes()
}
