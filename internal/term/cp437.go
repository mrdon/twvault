package term

import (
	"fmt"

	"golang.org/x/text/encoding/charmap"
)

// Glyphs is how each CP437 byte looks on a PC text screen, as UTF-8.
// Unlike a byte stream, a screen cell shows a glyph for every code,
// including the control range (☺, ♥, ►, ↑ ...) and DEL (⌂).
var Glyphs = func() [256]string {
	var g [256]string
	low := []rune(" ☺☻♥♦♣♠•◘○◙♂♀♪♫☼►◄↕‼¶§▬↨↑↓→←∟↔▲▼")
	for i := range 256 {
		switch {
		case i < 0x20:
			g[i] = string(low[i])
		case i == 0x7F:
			g[i] = "⌂"
		case i == 0xFF:
			g[i] = " " // non-breaking space
		default:
			g[i] = string(charmap.CodePage437.DecodeByte(byte(i)))
		}
	}
	return g
}()

// CellSGR selects a text-mode cell's colours as 24-bit VGA palette
// colours. fg and bg are VGA colour numbers (0-15, the DOS attribute
// nibbles); blink adds SGR 5.
func CellSGR(fg, bg int, blink bool) string {
	s := "\x1b[0"
	if blink {
		s += ";5"
	}
	c, d := vga[fg&15], vga[bg&15]
	return s + fmt.Sprintf(";38;2;%d;%d;%d;48;2;%d;%d;%dm", c[0], c[1], c[2], d[0], d[1], d[2])
}
