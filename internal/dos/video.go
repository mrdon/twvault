package dos

import (
	"fmt"
	"strings"

	"github.com/mrdon/twvault/internal/cpu"
	"github.com/mrdon/twvault/internal/log"
)

// The text screen is 80x25 colour text at B800:0000 (char, attr pairs).
// Guest video memory is the screen model itself, so direct video writes,
// BIOS writes and DOS output all see one consistent screen. The cursor lives
// in the BIOS data area (40:50 col, 40:51 row) for the same reason.
const (
	scrSeg     = 0xB800
	scrCols    = 80
	scrRows    = 25
	defAttr    = 0x07
	bdaSeg     = 0x40
	bdaCurPos  = 0x50
	bdaCurType = 0x60
	bdaPage    = 0x62
)

// VideoOutput selects what happens to BIOS (INT 10h) screen output.
type VideoOutput int

const (
	// VideoLocalOnly updates the screen model only (the local sysop
	// screen); the user sees DOS console output only. This is the default.
	VideoLocalOnly VideoOutput = iota
	// VideoForward also translates INT 10h output into ANSI sequences sent
	// to Console.Out, for programs that do their user output via the BIOS.
	VideoForward
)

// videoState is the video part of conState.
type videoState struct {
	out    VideoOutput
	inited bool
	ob     []byte // pending forwarded output

	// What we believe the remote terminal's cursor/attribute are.
	termKnown bool
	termRow   int
	termCol   int
	attrKnown bool
	termAttr  byte

	// ANSI interpreter for rendering DOS output into the screen model.
	ansiAttr byte
	esc      int // 0 none, 1 after ESC, 2 in CSI
	escBuf   []byte
	saveRow  int
	saveCol  int

	// brightBG: attribute bit 7 is background intensity, not blink.
	brightBG bool
}

// SetVideoMode chooses whether BIOS video output is forwarded to the user.
func (m *Machine) SetVideoMode(mode VideoOutput) { m.con.video.out = mode }

// initVideo clears the screen to grey-on-black spaces. It runs lazily on
// first use, and only if nothing has been written to video memory yet.
func (m *Machine) initVideo() {
	v := &m.con.video
	if v.inited {
		return
	}
	v.inited = true
	v.ansiAttr = defAttr
	base := cpu.Linear(scrSeg, 0)
	for _, b := range m.CPU.Mem[base : base+scrCols*scrRows*2] {
		if b != 0 {
			return
		}
	}
	m.clearRect(0, 0, scrRows-1, scrCols-1, defAttr)
}

// Screen returns the 25 text rows from video memory, trailing spaces
// trimmed. NUL cells read as spaces.
func (m *Machine) Screen() []string {
	m.initVideo()
	rows := make([]string, scrRows)
	var sb strings.Builder
	for r := 0; r < scrRows; r++ {
		sb.Reset()
		for c := 0; c < scrCols; c++ {
			ch, _ := m.cell(r, c)
			if ch == 0 {
				ch = ' '
			}
			sb.WriteByte(ch)
		}
		rows[r] = strings.TrimRight(sb.String(), " ")
	}
	return rows
}

func cellOff(r, c int) uint16 { return uint16((r*scrCols + c) * 2) }

func (m *Machine) cell(r, c int) (ch, attr byte) {
	off := cellOff(r, c)
	return m.CPU.Read8(scrSeg, off), m.CPU.Read8(scrSeg, off+1)
}

func (m *Machine) setCell(r, c int, ch, attr byte) {
	off := cellOff(r, c)
	m.CPU.Write8(scrSeg, off, ch)
	m.CPU.Write8(scrSeg, off+1, attr)
}

func clampInt(v, lo, hi int) int { return max(lo, min(v, hi)) }

func (m *Machine) cursor() (row, col int) {
	col = int(m.CPU.Read8(bdaSeg, bdaCurPos))
	row = int(m.CPU.Read8(bdaSeg, bdaCurPos+1))
	return clampInt(row, 0, scrRows-1), clampInt(col, 0, scrCols-1)
}

func (m *Machine) setCursor(row, col int) {
	m.CPU.Write8(bdaSeg, bdaCurPos, byte(clampInt(col, 0, scrCols-1)))
	m.CPU.Write8(bdaSeg, bdaCurPos+1, byte(clampInt(row, 0, scrRows-1)))
}

func (m *Machine) clearRect(top, left, bottom, right int, attr byte) {
	for r := top; r <= bottom; r++ {
		for c := left; c <= right; c++ {
			m.setCell(r, c, ' ', attr)
		}
	}
}

// scrollRect scrolls a window up (or down) by n lines, filling with attr.
// n == 0 or n >= window height clears the window.
func (m *Machine) scrollRect(up bool, n, top, left, bottom, right int, attr byte) {
	h := bottom - top + 1
	if n <= 0 || n >= h {
		m.clearRect(top, left, bottom, right, attr)
		return
	}
	for i := 0; i < h-n; i++ {
		dst, src := top+i, top+i+n
		if !up {
			dst, src = bottom-i, bottom-i-n
		}
		for c := left; c <= right; c++ {
			ch, a := m.cell(src, c)
			m.setCell(dst, c, ch, a)
		}
	}
	if up {
		m.clearRect(bottom-n+1, left, bottom, right, attr)
	} else {
		m.clearRect(top, left, top+n-1, right, attr)
	}
}

// lineFeed moves the cursor down, scrolling the screen at the bottom.
// It reports whether the screen scrolled.
func (m *Machine) lineFeed(row, col int, attr byte) (int, int, bool) {
	if row < scrRows-1 {
		return row + 1, col, false
	}
	m.scrollRect(true, 1, 0, 0, scrRows-1, scrCols-1, attr)
	return row, col, true
}

// int10 is the BIOS video service.
func (m *Machine) int10() {
	m.initVideo()
	defer m.flushVideo()
	c := m.CPU
	switch c.AH() {
	case 0x00: // set mode
		mode := c.AL()
		c.Write8(bdaSeg, 0x49, mode&0x7F)
		if mode&0x80 == 0 {
			m.clearRect(0, 0, scrRows-1, scrCols-1, defAttr)
		}
		m.setCursor(0, 0)
		if m.fwd() {
			m.emit("\x1b[0m\x1b[2J\x1b[H")
			m.setTerm(0, 0)
			m.con.video.attrKnown, m.con.video.termAttr = true, defAttr
		}
	case 0x01: // cursor shape CH=start CL=end
		c.Write16(bdaSeg, bdaCurType, c.R[cpu.CX])
		if m.fwd() {
			if c.Reg8(5)&0x20 != 0 {
				m.emit("\x1b[?25l")
			} else {
				m.emit("\x1b[?25h")
			}
		}
	case 0x02: // set cursor position (page 0 only)
		if c.Reg8(7) == 0 {
			m.setCursor(int(c.Reg8(6)), int(c.Reg8(2)))
			m.fwdSyncCursor()
		}
	case 0x03: // get cursor position and shape
		r, col := m.cursor()
		c.SetReg8(6, byte(r))
		c.SetReg8(2, byte(col))
		c.R[cpu.CX] = c.Read16(bdaSeg, bdaCurType)
	case 0x05: // select active page
		c.Write8(bdaSeg, bdaPage, c.AL())
	case 0x06, 0x07: // scroll window up/down
		m.biosScroll(c.AH() == 0x06)
	case 0x08: // read char/attr at cursor
		r, col := m.cursor()
		ch, a := m.cell(r, col)
		c.SetAL(ch)
		c.SetAH(a)
	case 0x09, 0x0A: // write char (+attr) CX times at cursor
		m.biosWriteChars(c.AL(), c.Reg8(3), c.R[cpu.CX], c.AH() == 0x09)
	case 0x0E: // teletype
		m.teletype(c.AL(), -1)
	case 0x0F: // get video mode
		c.SetAL(3)
		c.SetAH(scrCols)
		c.SetReg8(7, 0)
	case 0x10: // palette
		if c.AL() == 0x03 { // BL=0: bright backgrounds, BL=1: blinking
			m.con.video.brightBG = c.Reg8(3) == 0
		}
	case 0x11: // character generator
		if c.AL() == 0x30 {
			c.R[cpu.CX] = 16
			c.SetReg8(2, scrRows-1)
			c.S[cpu.ES], c.R[cpu.BP] = 0, 0
		}
	case 0x12: // EGA/VGA information
		if c.Reg8(3) == 0x10 {
			c.SetReg8(7, 0) // BH colour
			c.SetReg8(3, 3) // BL 256K
			c.R[cpu.CX] = 0x0009
		}
	case 0x13:
		m.biosWriteString()
	case 0x1A: // display combination
		if c.AL() == 0x00 {
			c.SetAL(0x1A)
			c.R[cpu.BX] = 0x0008
		}
	default:
		log.Debug("int10 unhandled", "ah", fmt.Sprintf("%02X", c.AH()), "ax", fmt.Sprintf("%04X", c.R[cpu.AX]))
	}
}

func (m *Machine) biosScroll(up bool) {
	c := m.CPU
	top, left := int(c.Reg8(5)), int(c.Reg8(1))
	bottom := clampInt(int(c.Reg8(6)), 0, scrRows-1)
	right := clampInt(int(c.Reg8(2)), 0, scrCols-1)
	if top > bottom || left > right {
		return
	}
	n, attr := int(c.AL()), c.Reg8(7)
	m.scrollRect(up, n, top, left, bottom, right, attr)
	if m.fwd() {
		m.fwdScroll(up, n, top, left, bottom, right, attr)
	}
}

// biosWriteChars is AH=09/0A: write ch count times starting at the cursor,
// continuing onto following rows; the cursor doesn't move.
func (m *Machine) biosWriteChars(ch, attr byte, count uint16, withAttr bool) {
	r, col := m.cursor()
	pos := r*scrCols + col
	for i := 0; i < int(count) && pos < scrRows*scrCols; i, pos = i+1, pos+1 {
		rr, cc := pos/scrCols, pos%scrCols
		a := attr
		if !withAttr {
			_, a = m.cell(rr, cc)
		}
		m.setCell(rr, cc, ch, a)
		if m.fwd() {
			m.emitGlyph(rr, cc, ch, a)
		}
	}
}

// teletype is AH=0Eh: write AL at the cursor and advance, interpreting
// BEL, BS, CR and LF.
// attr < 0 keeps the attribute already in the cell (normal 0Eh behaviour).
func (m *Machine) teletype(ch byte, withAttr int) {
	r, col := m.cursor()
	_, attr := m.cell(r, col)
	if withAttr >= 0 {
		attr = byte(withAttr)
	} else if attr == 0 {
		attr = defAttr
	}
	scrolled := false
	switch ch {
	case 0x07:
		if m.fwd() {
			m.emit("\a")
		}
		return
	case 0x08:
		col = max(col-1, 0)
	case '\r':
		col = 0
	case '\n':
		r, col, scrolled = m.lineFeed(r, col, attr)
	default:
		m.setCell(r, col, ch, attr)
		if m.fwd() {
			m.emitGlyph(r, col, ch, attr)
		}
		col++
		if col >= scrCols {
			col = 0
			r, col, scrolled = m.lineFeed(r, col, attr)
		}
	}
	m.setCursor(r, col)
	if m.fwd() {
		if scrolled {
			m.fwdScroll(true, 1, 0, 0, scrRows-1, scrCols-1, attr)
		}
		m.fwdSyncCursor()
	}
}

// biosWriteString is AH=13h: ES:BP string, CX length, DH/DL position,
// BL attribute; AL bit0 = update cursor, bit1 = string has attributes.
func (m *Machine) biosWriteString() {
	c := m.CPU
	if c.Reg8(7) != 0 {
		return
	}
	mode, attr := c.AL(), c.Reg8(3)
	saveR, saveC := m.cursor()
	m.setCursor(int(c.Reg8(6)), int(c.Reg8(2)))
	m.fwdSyncCursor()
	es, bp := c.S[cpu.ES], c.R[cpu.BP]
	for i := uint16(0); i < c.R[cpu.CX]; i++ {
		ch := c.Read8(es, bp)
		bp++
		a := attr
		if mode&2 != 0 {
			a = c.Read8(es, bp)
			bp++
		}
		m.teletype(ch, int(a))
	}
	if mode&1 == 0 {
		m.setCursor(saveR, saveC)
		m.fwdSyncCursor()
	}
}
