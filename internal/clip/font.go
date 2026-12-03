package clip

import (
	_ "embed"

	"golang.org/x/text/encoding/charmap"
)

// vga8x16.bin is the IBM VGA 8x16 text font, CP437 order, 16 bytes a
// glyph (one per row, the high bit leftmost). It was rasterised from
// Web437_IBM_VGA_9x16.woff in VileR's Ultimate Oldschool PC Font Pack
// (https://int10h.org/oldschool-pc-fonts/, CC BY-SA 4.0, see
// LICENSE-oldschool-pc-fonts.txt), the font twvault's and TW Kelvin's
// web terminals use, at its native 16px, so the clips match them.
//
//go:embed vga8x16.bin
var vgaFont []byte

const (
	cellW = 9 // VGA text mode draws 9-dot cells from the 8-dot font
	cellH = 16
)

// cp437 maps the screen model's runes back to font positions.
var cp437 = func() map[rune]byte {
	m := make(map[rune]byte, 256)
	for i := 255; i >= 0; i-- {
		m[charmap.CodePage437.DecodeByte(byte(i))] = byte(i)
	}
	return m
}()

// glyphRow is row y (0-15) of character c as 9 dots, bit 8 leftmost. The
// ninth column repeats the eighth for the line-drawing characters
// (C0h-DFh), as the VGA did, so horizontal lines join up; it is blank
// for the rest.
func glyphRow(c byte, y int) uint16 {
	b := vgaFont[int(c)*cellH+y]
	row := uint16(b) << 1
	if c >= 0xC0 && c <= 0xDF && b&1 != 0 {
		row |= 1
	}
	return row
}
