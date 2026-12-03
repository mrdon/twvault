// Package screen renders an ANSI byte stream onto a character grid, so
// the text a player sees can be read back as lines even when the program
// positions the cursor, overwrites, or clears the screen.
//
// Adapted from the terminal buffer in github.com/mrdon/twist
// (internal/terminal/buffer.go and stream_processor.go): colours are
// dropped, the escape parser is a byte state machine so a sequence split
// across writes still parses, and input is CP437, as DOS doors send it.
package screen

import (
	"strconv"
	"strings"

	"golang.org/x/text/encoding/charmap"
)

// Default dimensions: a DOS text screen.
const (
	Width  = 80
	Height = 25
)

// Screen is a character grid with a cursor. It is not safe for concurrent
// use.
type Screen struct {
	w, h   int
	cells  [][]rune
	attrs  [][]uint8 // each cell's VGA attribute (color.go)
	pen    pen       // the attribute SGR has set for new text
	x, y   int
	sx, sy int // saved cursor (ESC[s / ESC[u)

	state  int    // parser state, see below
	params []byte // CSI parameter bytes collected so far
}

const (
	stText = iota
	stEsc  // after ESC
	stCSI  // after ESC [
)

// New returns a blank w×h screen.
func New(w, h int) *Screen {
	s := &Screen{w: w, h: h, cells: make([][]rune, h), attrs: make([][]uint8, h), pen: defaultPen}
	s.clear()
	return s
}

// Write renders CP437 bytes. It never fails.
func (s *Screen) Write(p []byte) (int, error) {
	for _, b := range p {
		s.feed(b)
	}
	return len(p), nil
}

func (s *Screen) feed(b byte) {
	switch s.state {
	case stEsc:
		if b == '[' {
			s.state, s.params = stCSI, s.params[:0]
			return
		}
		s.state = stText // two-byte escape: ignored
		return
	case stCSI:
		if b >= 0x40 && b <= 0x7E {
			s.state = stText
			s.csi(b, string(s.params))
			return
		}
		if len(s.params) < 32 {
			s.params = append(s.params, b)
		}
		return
	}
	switch b {
	case 0x1B:
		s.state = stEsc
	case '\r':
		s.x = 0
	case '\n':
		s.newline()
	case '\b':
		if s.x > 0 {
			s.x--
		}
	case '\t':
		s.x = min((s.x/8+1)*8, s.w-1)
	case 0x0C: // form feed: BBS software treats it as clear screen
		s.clear()
	case 0x07, 0x00:
	default:
		s.put(charmap.CodePage437.DecodeByte(b))
	}
}

func (s *Screen) put(r rune) {
	if s.x >= s.w { // DOS ANSI wraps at the right margin
		s.x = 0
		s.newline()
	}
	s.cells[s.y][s.x] = r
	s.attrs[s.y][s.x] = s.pen.attr()
	s.x++
}

func (s *Screen) newline() {
	s.y++
	if s.y >= s.h {
		copy(s.cells, s.cells[1:])
		copy(s.attrs, s.attrs[1:])
		s.cells[s.h-1], s.attrs[s.h-1] = blankRow(s.w), s.blankAttrs()
		s.y = s.h - 1
	}
}

func blankRow(w int) []rune {
	r := make([]rune, w)
	for i := range r {
		r[i] = ' '
	}
	return r
}

func (s *Screen) clear() {
	for y := range s.cells {
		s.cells[y], s.attrs[y] = blankRow(s.w), s.blankAttrs()
	}
	s.x, s.y = 0, 0
}

// csi applies a control sequence: final byte f with parameters ps.
func (s *Screen) csi(f byte, ps string) {
	if strings.HasPrefix(ps, "?") { // private modes (cursor visibility...)
		return
	}
	args := parseParams(ps)
	n := func(i, def int) int {
		if i < len(args) && args[i] > 0 {
			return args[i]
		}
		return def
	}
	switch f {
	case 'H', 'f':
		s.y, s.x = clamp(n(0, 1)-1, s.h), clamp(n(1, 1)-1, s.w)
	case 'A':
		s.y = clamp(s.y-n(0, 1), s.h)
	case 'B':
		s.y = clamp(s.y+n(0, 1), s.h)
	case 'C':
		s.x = clamp(s.x+n(0, 1), s.w)
	case 'D':
		s.x = clamp(s.x-n(0, 1), s.w)
	case 'J':
		s.eraseDisplay(n(0, 0))
	case 'K':
		s.eraseLine(n(0, 0))
	case 's':
		s.sx, s.sy = s.x, s.y
	case 'u':
		s.x, s.y = s.sx, s.sy
	case 'm':
		s.pen.sgr(args)
	}
}

func (s *Screen) eraseDisplay(mode int) {
	switch mode {
	case 0:
		s.eraseLine(0)
		for y := s.y + 1; y < s.h; y++ {
			s.cells[y], s.attrs[y] = blankRow(s.w), s.blankAttrs()
		}
	case 1:
		s.eraseLine(1)
		for y := 0; y < s.y; y++ {
			s.cells[y], s.attrs[y] = blankRow(s.w), s.blankAttrs()
		}
	case 2:
		s.clear() // ANSI.SYS also homes the cursor
	}
}

func (s *Screen) eraseLine(mode int) {
	from, to := s.x, s.w
	switch mode {
	case 1:
		from, to = 0, min(s.x+1, s.w)
	case 2:
		from = 0
	}
	a := s.pen.blank()
	for x := from; x < to; x++ {
		s.cells[s.y][x], s.attrs[s.y][x] = ' ', a
	}
}

func parseParams(ps string) []int {
	if ps == "" {
		return nil
	}
	var out []int
	for _, p := range strings.Split(ps, ";") {
		v, _ := strconv.Atoi(p)
		out = append(out, v)
	}
	return out
}

func clamp(v, n int) int { return max(0, min(v, n-1)) }

// Lines returns the screen's rows with trailing blanks trimmed, leaving
// out blank rows at the bottom.
func (s *Screen) Lines() []string {
	out := make([]string, s.h)
	last := -1
	for y, row := range s.cells {
		out[y] = strings.TrimRight(string(row), " ")
		if out[y] != "" {
			last = y
		}
	}
	return out[:last+1]
}

// Line returns row y with trailing blanks trimmed.
func (s *Screen) Line(y int) string {
	if y < 0 || y >= s.h {
		return ""
	}
	return strings.TrimRight(string(s.cells[y]), " ")
}

// Cursor returns the cursor position, 0-based.
func (s *Screen) Cursor() (row, col int) {
	return s.y, min(s.x, s.w-1)
}

// CursorLine returns the text on the cursor's row up to the cursor: at
// an input wait, the prompt being answered.
func (s *Screen) CursorLine() string {
	return strings.TrimRight(string(s.cells[s.y][:min(s.x, s.w)]), " ")
}
