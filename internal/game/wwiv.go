package game

import (
	"fmt"
	"io"
)

// wwivColors are WWIV's default user colours for codes 0-9, as PC text
// attributes (low nibble foreground, bit 3 bright, bits 4-6 background,
// bit 7 blink).
var wwivColors = [10]byte{0x07, 0x0B, 0x0E, 0x05, 0x1F, 0x02, 0x8C, 0x09, 0x0E, 0x09}

// dosToANSI maps a PC colour number to its ANSI SGR colour number.
var dosToANSI = [8]byte{0, 4, 2, 6, 1, 5, 3, 7}

// wwivWriter does the output translation the WWIV BBS did for chain
// programs: Ctrl-C followed by a digit selects one of the user's colours
// and a form feed clears the screen. Everything else passes through.
type wwivWriter struct {
	w       io.Writer
	pending bool // the last byte written was Ctrl-C
}

func newWWIVWriter(w io.Writer) io.Writer { return &wwivWriter{w: w} }

func (ww *wwivWriter) Write(p []byte) (int, error) {
	out := make([]byte, 0, len(p)+16)
	for _, b := range p {
		switch {
		case ww.pending:
			ww.pending = false
			if b >= '0' && b <= '9' {
				out = append(out, sgr(wwivColors[b-'0'])...)
			}
		case b == 0x03:
			ww.pending = true
		case b == '\f':
			out = append(out, "\x1b[2J\x1b[H"...)
		default:
			out = append(out, b)
		}
	}
	if _, err := ww.w.Write(out); err != nil {
		return 0, err
	}
	return len(p), nil
}

// sgr renders a PC text attribute as an ANSI Select Graphic Rendition.
func sgr(attr byte) string {
	s := "\x1b[0"
	if attr&0x08 != 0 {
		s += ";1"
	}
	if attr&0x80 != 0 {
		s += ";5"
	}
	return s + fmt.Sprintf(";%d;%dm", 30+dosToANSI[attr&7], 40+dosToANSI[attr>>4&7])
}
