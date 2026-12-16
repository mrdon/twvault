package ending

import "strings"

// font is the big font: 5x7 pixels a letter, our own dot-matrix letters,
// drawn for the endings. A character it lacks draws as a space.
var font = map[rune][7]string{
	'A': {".###.", "#...#", "#...#", "#####", "#...#", "#...#", "#...#"},
	'B': {"####.", "#...#", "#...#", "####.", "#...#", "#...#", "####."},
	'C': {".###.", "#...#", "#....", "#....", "#....", "#...#", ".###."},
	'D': {"####.", "#...#", "#...#", "#...#", "#...#", "#...#", "####."},
	'E': {"#####", "#....", "#....", "####.", "#....", "#....", "#####"},
	'F': {"#####", "#....", "#....", "####.", "#....", "#....", "#...."},
	'G': {".###.", "#...#", "#....", "#.###", "#...#", "#...#", ".####"},
	'H': {"#...#", "#...#", "#...#", "#####", "#...#", "#...#", "#...#"},
	'I': {".###.", "..#..", "..#..", "..#..", "..#..", "..#..", ".###."},
	'J': {"..###", "...#.", "...#.", "...#.", "#..#.", "#..#.", ".##.."},
	'K': {"#...#", "#..#.", "#.#..", "##...", "#.#..", "#..#.", "#...#"},
	'L': {"#....", "#....", "#....", "#....", "#....", "#....", "#####"},
	'M': {"#...#", "##.##", "#.#.#", "#.#.#", "#...#", "#...#", "#...#"},
	'N': {"#...#", "##..#", "#.#.#", "#..##", "#...#", "#...#", "#...#"},
	'O': {".###.", "#...#", "#...#", "#...#", "#...#", "#...#", ".###."},
	'P': {"####.", "#...#", "#...#", "####.", "#....", "#....", "#...."},
	'Q': {".###.", "#...#", "#...#", "#...#", "#.#.#", "#..#.", ".##.#"},
	'R': {"####.", "#...#", "#...#", "####.", "#.#..", "#..#.", "#...#"},
	'S': {".####", "#....", "#....", ".###.", "....#", "....#", "####."},
	'T': {"#####", "..#..", "..#..", "..#..", "..#..", "..#..", "..#.."},
	'U': {"#...#", "#...#", "#...#", "#...#", "#...#", "#...#", ".###."},
	'V': {"#...#", "#...#", "#...#", "#...#", "#...#", ".#.#.", "..#.."},
	'W': {"#...#", "#...#", "#...#", "#.#.#", "#.#.#", "##.##", "#...#"},
	'X': {"#...#", "#...#", ".#.#.", "..#..", ".#.#.", "#...#", "#...#"},
	'Y': {"#...#", "#...#", ".#.#.", "..#..", "..#..", "..#..", "..#.."},
	'Z': {"#####", "....#", "...#.", "..#..", ".#...", "#....", "#####"},
	' ': {".....", ".....", ".....", ".....", ".....", ".....", "....."},
	'0': {".###.", "#...#", "#..##", "#.#.#", "##..#", "#...#", ".###."},
	'1': {"..#..", ".##..", "..#..", "..#..", "..#..", "..#..", ".###."},
	'2': {".###.", "#...#", "....#", "...#.", "..#..", ".#...", "#####"},
	'3': {"####.", "....#", "....#", ".###.", "....#", "....#", "####."},
	'4': {"...#.", "..##.", ".#.#.", "#..#.", "#####", "...#.", "...#."},
	'5': {"#####", "#....", "####.", "....#", "....#", "#...#", ".###."},
	'6': {".###.", "#....", "#....", "####.", "#...#", "#...#", ".###."},
	'7': {"#####", "....#", "...#.", "..#..", ".#...", ".#...", ".#..."},
	'8': {".###.", "#...#", "#...#", ".###.", "#...#", "#...#", ".###."},
	'9': {".###.", "#...#", "#...#", ".####", "....#", "....#", ".###."},
	',': {".....", ".....", ".....", ".....", ".....", "..#..", ".#..."},
}

// bigPixels lays out a word as pixel rows, gap pixels between letters.
func bigPixels(word string, gap int) [7]string {
	var rows [7]string
	letters := []rune(strings.ToUpper(word))
	for y := range 7 {
		parts := make([]string, len(letters))
		for i, ch := range letters {
			g, ok := font[ch]
			if !ok {
				g = font[' ']
			}
			parts[i] = g[y]
		}
		rows[y] = strings.Join(parts, strings.Repeat(".", gap))
	}
	return rows
}

// paint is a gradient entry: a colour (a solid block) or a textured
// character, for one pixel row of the big font.
type paint struct {
	ch     rune
	fg, bg int
}

func solid(fg int) paint        { return paint{'█', fg, 0} }
func tex(ch rune, fg int) paint { return paint{ch, fg, 0} }
func (p paint) cell() *cell     { return &cell{p.ch, p.fg, p.bg} }
func grad(fgs ...int) (out []paint) {
	for _, f := range fgs {
		out = append(out, solid(f))
	}
	return out
}

// bigCells renders a word in the big font as rows of cells.
//
//	tall (default): a pixel is two columns by one row (near square on
//	  VGA), a letter 10x7 cells, a column between letters: VICTORY is
//	  76 wide. g[y] paints pixel row y; shadow (if not nil) fills the
//	  empty cell one down and one right of a lit one, the drop shadow
//	  of 1990s block lettering.
//	small: a pixel is one column by half a row (half blocks), a letter
//	  5x4 cells, for long names. ANSI.SYS has 16 foregrounds but only 8
//	  backgrounds, so a cell of two colours puts the dark one behind.
func bigCells(word string, g []paint, shadow *paint, small bool) [][]*cell {
	at := func(y int) paint { return g[min(y, len(g)-1)] }
	if small {
		px := bigPixels(word, 1)
		w := len(px[0])
		lit := func(x, y int) int {
			if y < 7 && px[y][x] == '#' {
				return at(y).fg
			}
			return -1
		}
		rows := make([][]*cell, 4)
		for r := range 4 {
			row := make([]*cell, w)
			for x := range w {
				row[x] = half(lit(x, 2*r), lit(x, 2*r+1))
			}
			rows[r] = row
		}
		return rows
	}
	px := bigPixels(word, 0)
	n := len(px[0]) / 5
	w := n*11 - 1
	lit := make([][]*cell, 0, 8)
	for y := range 7 {
		row := make([]*cell, w+1)
		for i := range n {
			for x := range 5 {
				if px[y][i*5+x] != '#' {
					continue
				}
				c := at(y).cell()
				row[i*11+2*x] = c
				row[i*11+2*x+1] = c
			}
		}
		lit = append(lit, row)
	}
	lit = append(lit, make([]*cell, w+1))
	if shadow == nil {
		return lit
	}
	out := make([][]*cell, len(lit))
	for y, row := range lit {
		o := make([]*cell, len(row))
		for x, c := range row {
			switch {
			case c != nil:
				o[x] = c
			case y > 0 && x > 0 && lit[y-1][x-1] != nil:
				o[x] = shadow.cell()
			}
		}
		out[y] = o
	}
	return out
}

// half is one cell of two pixels (-1: off).
func half(top, bot int) *cell {
	switch {
	case top < 0 && bot < 0:
		return nil
	case top == bot:
		return &cell{'█', top, 0}
	case bot < 0:
		return &cell{'▀', top, 0}
	case top < 0:
		return &cell{'▄', bot, 0}
	case bot < 8:
		return &cell{'▀', top, bot}
	case top < 8:
		return &cell{'▄', bot, top}
	}
	return &cell{'█', top, 0} // two bright colours: the top wins
}

// big draws a word in the big font at row, centred.
func (s *Stream) big(row int, word string, g []paint, shadow *paint, small bool) *Stream {
	rows := bigCells(word, g, shadow, small)
	w := len(rows[0])
	if shadow != nil {
		w--
	}
	x := center(w)
	for i, c := range rows {
		s.cells(row+i, x, c)
	}
	return s
}

// bigLetters draws a word (tall) one letter at a time, pausing between.
func (s *Stream) bigLetters(row int, word string, g []paint, shadow *paint, ms int) *Stream {
	rows := bigCells(word, g, shadow, false)
	x0 := center(len(rows[0]) - 1)
	for i := range len([]rune(word)) {
		from := i * 11
		to := min(from+12, len(rows[0]))
		for r, c := range rows {
			s.cells(row+r, x0+from, c[from:to])
		}
		s.pause(ms)
	}
	return s
}

// fitsTall: the word in the tall font fits 80 columns.
func fitsTall(word string) bool { return runeLen(word)*11 <= 80 }

// fitsSmall: the word in the small font fits 78 columns.
func fitsSmall(word string) bool { return runeLen(word)*6-1 <= 78 }

// box draws a double-line box (inner w x h), or a single-line one.
func (s *Stream) box(row, col, w, h, fg, bg int, single bool) *Stream {
	ch := []rune("╔╗╚╝═║")
	if single {
		ch = []rune("┌┐└┘─│")
	}
	tl, tr, bl, br, hz, vt := string(ch[0]), string(ch[1]), string(ch[2]), string(ch[3]), string(ch[4]), string(ch[5])
	s.at(row, col).color(fg, bg).raw(tl + strings.Repeat(hz, w) + tr)
	for i := 1; i <= h; i++ {
		s.at(row+i, col).color(fg, bg).raw(vt).raw(strings.Repeat(" ", w)).raw(vt)
	}
	s.at(row+h+1, col).color(fg, bg).raw(bl + strings.Repeat(hz, w) + br)
	return s
}
