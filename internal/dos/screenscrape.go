package dos

import (
	"bytes"
	"io"
	"strconv"
	"time"

	"github.com/mrdon/twvault/internal/cpu"
	"github.com/mrdon/twvault/internal/term"
)

// Screen scraping is for plain console programs that draw straight into
// video memory (Turbo BASIC programs, for example, which DoorWay ran with
// "/v:d"). With it enabled the user never sees program output directly:
// DOS console output is only rendered into the screen model, and the
// model (video memory at B800) is diffed against what the remote terminal
// was last sent; changed cells go out as ANSI. Flushes happen when the
// program waits for input and every scrapeInterval while it runs.

const scrapeInterval = 40 * time.Millisecond

// scrollProbe is how many lines of upward scroll a flush looks for.
const scrollProbe = 4

// screenScraper is what the remote terminal is believed to show.
type screenScraper struct {
	out     io.Writer
	shadow  [scrRows * scrCols * 2]byte
	painted bool
	row     int // remote cursor row, -1 when unknown
	col     int
	attr    int // remote SGR attribute, -1 when unknown
	hidden  int // remote cursor visibility: -1 unknown, 0 shown, 1 hidden
	last    time.Time
	buf     []byte
	// direct draws for a modern terminal (UTF-8, 24-bit colour); see
	// AttachLocalScreen.
	direct bool
	// bright is the background-intensity mode the screen was drawn in.
	bright bool
}

// EnableScreenScrape sends the user the text screen instead of the
// program's DOS console output; see the comment above. It replaces
// VideoForward.
func (m *Machine) EnableScreenScrape() {
	m.con.video.out = VideoLocalOnly
	m.scrape = &screenScraper{out: m.local.Out, row: -1, attr: -1, hidden: -1}
}

// scrapeTick flushes the screen if the last flush was long enough ago.
func (m *Machine) scrapeTick() {
	if s := m.scrape; s != nil && time.Since(s.last) >= scrapeInterval {
		m.scrapeFlush()
	}
}

// scrapeFlush sends the remote terminal whatever changed on the screen.
func (m *Machine) scrapeFlush() {
	s := m.scrape
	if s == nil || s.out == nil {
		return
	}
	s.last = time.Now()
	m.initVideo()
	base := cpu.Linear(scrSeg, 0)
	mem := m.CPU.Mem[base : base+uint32(len(s.shadow))]
	if m.repaintReq.Swap(false) || s.bright != m.con.video.brightBG {
		s.painted, s.bright = false, m.con.video.brightBG
	}
	if !s.painted {
		s.painted = true
		s.attr, s.hidden = -1, -1
		// Keep scrolling inside the 25-line screen on a taller terminal:
		// scroll() mirrors a scroll with line feeds at row 25.
		s.buf = append(s.buf, "\x1b[1;25r"...)
		if s.direct {
			s.setAttr(defAttr) // erase to the DOS background colour
		} else {
			s.buf = append(s.buf, "\x1b[0m"...)
		}
		s.buf = append(s.buf, "\x1b[2J\x1b[H"...)
		for i := 0; i < len(s.shadow); i += 2 {
			s.shadow[i], s.shadow[i+1] = ' ', defAttr
		}
		s.row, s.col, s.attr = 0, 0, defAttr
	}
	if !bytes.Equal(mem, s.shadow[:]) {
		if a, ok := blankAttr(mem); ok {
			s.setAttr(a)
			s.buf = append(s.buf, "\x1b[2J"...)
			copy(s.shadow[:], mem)
		}
		s.scroll(mem)
		for r := 0; r < scrRows; r++ {
			s.diffRow(mem, r)
		}
	}
	s.syncCursor(m)
	if len(s.buf) > 0 {
		s.out.Write(s.buf)
		s.buf = s.buf[:0]
	}
}

// scrapeDone flushes the program's last screen and, on the player's
// connection, resets the scroll region set when the screen was painted
// (AttachLocalScreen callers reset theirs with LocalScreenReset).
func (m *Machine) scrapeDone() {
	m.scrapeFlush()
	if s := m.scrape; s != nil && s.out != nil && s.painted && !s.direct {
		s.out.Write([]byte("\x1b[r"))
	}
}

func rowBytes(b []byte, r int) []byte { return b[r*scrCols*2 : (r+1)*scrCols*2] }

// equalRows counts rows of mem that match the shadow scrolled up by k.
func (s *screenScraper) equalRows(mem []byte, k int) int {
	n := 0
	for r := 0; r+k < scrRows; r++ {
		if bytes.Equal(rowBytes(mem, r), rowBytes(s.shadow[:], r+k)) {
			n++
		}
	}
	return n
}

// scroll detects the screen having scrolled up and, if mirroring that
// saves redrawing at least two rows, scrolls the remote terminal too.
func (s *screenScraper) scroll(mem []byte) {
	best, bestN := 0, s.equalRows(mem, 0)+1
	for k := 1; k <= scrollProbe; k++ {
		if n := s.equalRows(mem, k); n > bestN {
			best, bestN = k, n
		}
	}
	if best == 0 {
		return
	}
	s.setAttr(defAttr) // new lines take the current background
	s.moveTo(scrRows-1, 0)
	for i := 0; i < best; i++ {
		s.buf = append(s.buf, '\n')
	}
	copy(s.shadow[:], s.shadow[best*scrCols*2:])
	for i := (scrRows - best) * scrCols * 2; i < len(s.shadow); i += 2 {
		s.shadow[i], s.shadow[i+1] = ' ', defAttr
	}
}

// diffRow redraws the changed cells of row r. Short runs of unchanged
// cells between changes are redrawn too, as that is cheaper than moving.
func (s *screenScraper) diffRow(mem []byte, r int) {
	cur, old := rowBytes(mem, r), rowBytes(s.shadow[:], r)
	if bytes.Equal(cur, old) {
		return
	}
	if a, ok := blankAttr(cur); ok {
		s.setAttr(a)
		s.moveTo(r, 0)
		s.buf = append(s.buf, "\x1b[2K"...)
		copy(old, cur)
		return
	}
	const gap = 4
	for c := 0; c < scrCols; {
		if cur[c*2] == old[c*2] && cur[c*2+1] == old[c*2+1] {
			c++
			continue
		}
		end, same := c, 0
		for e := c; e < scrCols && same <= gap; e++ {
			if cur[e*2] == old[e*2] && cur[e*2+1] == old[e*2+1] {
				same++
			} else {
				end, same = e, 0
			}
		}
		s.moveTo(r, c)
		for i := c; i <= end; i++ {
			s.glyph(cur[i*2], cur[i*2+1])
		}
		copy(old[c*2:(end+1)*2], cur[c*2:(end+1)*2])
		c = end + 1
	}
}

// blankAttr reports whether cells are all blank in one attribute with a
// black background, so an ANSI erase (which fills with the current
// background) reproduces them on any terminal.
func blankAttr(cells []byte) (byte, bool) {
	a := cells[1]
	if a&0x70 != 0 {
		return 0, false
	}
	for i := 0; i < len(cells); i += 2 {
		if ch := cells[i]; (ch != ' ' && ch != 0) || cells[i+1] != a {
			return 0, false
		}
	}
	return a, true
}

func (s *screenScraper) glyph(ch, attr byte) {
	s.setAttr(attr)
	if s.direct {
		s.buf = append(s.buf, term.Glyphs[ch]...)
	} else {
		s.buf = append(s.buf, glyphByte(ch))
	}
	s.col++
	if s.col >= scrCols {
		s.row = -1 // terminals differ on deferred wrap
	}
}

func (s *screenScraper) setAttr(a byte) {
	if s.attr != int(a) {
		if s.direct {
			s.buf = append(s.buf, cellSGR(a, s.bright)...)
		} else {
			s.buf = append(s.buf, sgr(a)...)
		}
		s.attr = int(a)
	}
}

func (s *screenScraper) moveTo(r, c int) {
	switch {
	case s.row == r && s.col == c:
		return
	case s.row == r && c == 0:
		s.buf = append(s.buf, '\r')
	case s.row >= 0 && s.row+1 == r && c == 0:
		s.buf = append(s.buf, '\r', '\n')
	default:
		s.buf = append(s.buf, "\x1b["+strconv.Itoa(r+1)+";"+strconv.Itoa(c+1)+"H"...)
	}
	s.row, s.col = r, c
}

// syncCursor moves the remote cursor to the BIOS cursor and mirrors its
// visibility (INT 10h AH=01 with CH bit 5 set, or a start line below the
// end line, hides it on a VGA).
func (s *screenScraper) syncCursor(m *Machine) {
	hidden := 0
	if ct := m.CPU.Read16(bdaSeg, bdaCurType); ct&0x2000 != 0 || ct>>8&0x1F > ct&0x1F {
		hidden = 1
	}
	if hidden != s.hidden {
		if hidden == 1 {
			s.buf = append(s.buf, "\x1b[?25l"...)
		} else {
			s.buf = append(s.buf, "\x1b[?25h"...)
		}
		s.hidden = hidden
	}
	s.moveTo(m.cursor())
}
