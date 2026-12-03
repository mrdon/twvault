package screen

// Colours, kept so a screen can be drawn as the player saw it (a clip,
// see internal/clip); the text accessors ignore them. Each cell holds a
// VGA text attribute, background<<4 | foreground, with VGA colour
// numbers (0 black, 1 blue, ... 7 light grey, 8-15 bright). Blinking is
// dropped: a still frame can't show it, and VGA's other use of that bit
// (bright backgrounds) never reached ANSI-BBS doors.

// ansiToVGA maps an ANSI colour index (30-37 order) to a VGA colour.
var ansiToVGA = [8]uint8{0, 4, 2, 6, 1, 5, 3, 7}

// pen is the SGR state, as ANSI.SYS kept it.
type pen struct {
	fg, bg       uint8 // ANSI indexes 0-7
	bold         bool  // bright foreground
	rev, conceal bool
}

var defaultPen = pen{fg: 7}

// attr is the VGA attribute text is drawn with.
func (p pen) attr() uint8 {
	fg, bg := ansiToVGA[p.fg], ansiToVGA[p.bg]
	if p.rev {
		fg, bg = bg, fg
	}
	if p.bold {
		fg |= 8
	}
	if p.conceal {
		fg = bg
	}
	return bg<<4 | fg
}

// blank is the attribute erased cells get: ANSI.SYS clears with the
// current colours.
func (p pen) blank() uint8 { return p.attr() }

func (s *Screen) blankAttrs() []uint8 {
	a := make([]uint8, s.w)
	b := s.pen.blank()
	for i := range a {
		a[i] = b
	}
	return a
}

// sgr applies Select Graphic Rendition parameters.
func (p *pen) sgr(ps []int) {
	if len(ps) == 0 {
		ps = []int{0}
	}
	for i := 0; i < len(ps); i++ {
		switch v := ps[i]; {
		case v == 0:
			*p = defaultPen
		case v == 1:
			p.bold = true
		case v == 22:
			p.bold = false
		case v == 7:
			p.rev = true
		case v == 27:
			p.rev = false
		case v == 8:
			p.conceal = true
		case v == 28:
			p.conceal = false
		case v >= 30 && v <= 37:
			p.fg = uint8(v - 30)
		case v == 39:
			p.fg = defaultPen.fg
		case v >= 40 && v <= 47:
			p.bg = uint8(v - 40)
		case v == 49:
			p.bg = defaultPen.bg
		case v >= 90 && v <= 97:
			p.fg, p.bold = uint8(v-90), true
		case v == 38 || v == 48: // extended colour (not ANSI.SYS): skip its arguments
			if i+1 < len(ps) && ps[i+1] == 5 {
				i += 2
			} else if i+1 < len(ps) && ps[i+1] == 2 {
				i += 4
			}
		}
	}
}

// Size is the screen's width and height in cells.
func (s *Screen) Size() (w, h int) { return s.w, s.h }

// Cell returns the character at column x, row y (0-based) and its VGA
// attribute.
func (s *Screen) Cell(x, y int) (rune, uint8) {
	return s.cells[y][x], s.attrs[y][x]
}
