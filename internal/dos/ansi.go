package dos

import (
	"strconv"
)

// This file has the two ANSI translations: BIOS video -> ANSI for
// VideoForward, and DOS console output (which may contain ANSI escapes)
// -> screen model, as ANSI.SYS would render it locally.

// dosToANSI maps DOS colour numbers (BGR bit order) to ANSI (RGB order).
var dosToANSI = [8]byte{0, 4, 2, 6, 1, 5, 3, 7}

// sgr returns the SGR sequence selecting DOS attribute a.
func sgr(a byte) string {
	b := []byte("\x1b[0")
	if a&0x08 != 0 {
		b = append(b, ";1"...)
	}
	if a&0x80 != 0 {
		b = append(b, ";5"...)
	}
	b = append(b, ';', '3', '0'+dosToANSI[a&7], ';', '4', '0'+dosToANSI[(a>>4)&7], 'm')
	return string(b)
}

func (m *Machine) fwd() bool {
	return m.con.video.out == VideoForward && m.local.Out != nil
}

func (m *Machine) emit(s string) { m.con.video.ob = append(m.con.video.ob, s...) }

func (m *Machine) flushVideo() {
	v := &m.con.video
	if len(v.ob) > 0 && m.local.Out != nil {
		m.local.Out.Write(v.ob)
	}
	v.ob = v.ob[:0]
}

func (m *Machine) setTerm(r, c int) {
	v := &m.con.video
	v.termKnown, v.termRow, v.termCol = true, r, c
}

// syncTo moves the remote cursor to (r, c) if it isn't already there.
func (m *Machine) syncTo(r, c int) {
	v := &m.con.video
	if v.termKnown && v.termRow == r && v.termCol == c {
		return
	}
	switch {
	case v.termKnown && v.termRow == r && c == 0:
		m.emit("\r")
	case v.termKnown && v.termRow == r && c == v.termCol-1:
		m.emit("\b")
	default:
		m.emit("\x1b[" + strconv.Itoa(r+1) + ";" + strconv.Itoa(c+1) + "H")
	}
	m.setTerm(r, c)
}

func (m *Machine) syncAttr(a byte) {
	v := &m.con.video
	if v.attrKnown && v.termAttr == a {
		return
	}
	m.emit(sgr(a))
	v.attrKnown, v.termAttr = true, a
}

// glyphByte makes a screen glyph safe to send: control bytes that would
// move the remote cursor are replaced with a space.
func glyphByte(ch byte) byte {
	switch ch {
	case 0x00, 0x07, 0x08, 0x09, 0x0A, 0x0B, 0x0C, 0x0D, 0x1B:
		return ' '
	}
	return ch
}

// emitGlyph draws one cell on the remote terminal.
func (m *Machine) emitGlyph(r, c int, ch, attr byte) {
	m.syncTo(r, c)
	m.syncAttr(attr)
	m.con.video.ob = append(m.con.video.ob, glyphByte(ch))
	v := &m.con.video
	v.termCol++
	if v.termCol >= scrCols {
		v.termKnown = false // terminals differ on deferred wrap
	}
}

// fwdSyncCursor moves the remote cursor to the model cursor.
func (m *Machine) fwdSyncCursor() {
	if m.fwd() {
		m.syncTo(m.cursor())
	}
}

// videoSyncCursor is called when the program blocks for input, so the
// remote cursor sits where the program last put it.
func (m *Machine) videoSyncCursor() {
	m.scrapeFlush()
	if !m.fwd() || !m.con.video.inited {
		return
	}
	m.fwdSyncCursor()
	m.flushVideo()
}

// fwdScroll mirrors a scroll that already happened in the model.
func (m *Machine) fwdScroll(up bool, n, top, left, bottom, right int, attr byte) {
	v := &m.con.video
	full := top == 0 && left == 0 && bottom == scrRows-1 && right == scrCols-1
	switch {
	case full && (n <= 0 || n >= scrRows):
		m.syncAttr(attr)
		m.emit("\x1b[2J")
		v.termKnown = false
	case full && up:
		m.syncAttr(attr)
		m.syncTo(scrRows-1, 0)
		for i := 0; i < n; i++ {
			m.emit("\n")
		}
		v.termKnown = false
	default:
		for r := top; r <= bottom; r++ {
			for c := left; c <= right; c++ {
				ch, a := m.cell(r, c)
				m.emitGlyph(r, c, ch, a)
			}
		}
	}
	m.fwdSyncCursor()
}

// renderANSI renders DOS console output into the screen model,
// interpreting the common ANSI.SYS escape sequences.
func (m *Machine) renderANSI(p []byte) {
	m.initVideo()
	v := &m.con.video
	r, c := m.cursor()
	for _, b := range p {
		switch v.esc {
		case 1:
			if b == '[' {
				v.esc, v.escBuf = 2, v.escBuf[:0]
			} else {
				v.esc = 0
			}
			continue
		case 2:
			switch {
			case b >= 0x30 && b <= 0x3F:
				if len(v.escBuf) < 32 {
					v.escBuf = append(v.escBuf, b)
				}
			case b >= 0x20 && b <= 0x2F: // intermediates: ignore
			default:
				v.esc = 0
				r, c = m.ansiCSI(b, r, c)
			}
			continue
		}
		switch b {
		case 0x1B:
			v.esc = 1
		case '\r':
			c = 0
		case '\n':
			r, c, _ = m.lineFeed(r, c, v.ansiAttr)
		case 0x08:
			c = max(c-1, 0)
		case '\t':
			c = min((c+8)&^7, scrCols-1)
		case 0x00, 0x07:
		default:
			m.setCell(r, c, b, v.ansiAttr)
			c++
			if c >= scrCols {
				r, c, _ = m.lineFeed(r, 0, v.ansiAttr)
			}
		}
	}
	m.setCursor(r, c)
	// The remote terminal processed the same bytes, so it should now agree.
	m.setTerm(r, c)
	v.attrKnown, v.termAttr = true, v.ansiAttr
}

// csiParams parses "n;n;n" with missing values as -1.
func csiParams(b []byte) []int {
	var out []int
	cur, have := 0, false
	for _, ch := range b {
		switch {
		case ch >= '0' && ch <= '9':
			cur, have = min(cur*10+int(ch-'0'), 9999), true
		case ch == ';':
			if !have {
				cur = -1
			}
			out = append(out, cur)
			cur, have = 0, false
		}
	}
	if !have {
		cur = -1
	}
	return append(out, cur)
}

func param(ps []int, i, def int) int {
	if i >= len(ps) || ps[i] < 0 {
		return def
	}
	return ps[i]
}

// ansiCSI executes a CSI sequence ending in final and returns the cursor.
func (m *Machine) ansiCSI(final byte, r, c int) (int, int) {
	v := &m.con.video
	ps := csiParams(v.escBuf)
	n := max(param(ps, 0, 1), 1)
	last := scrCols - 1
	switch final {
	case 'H', 'f':
		r, c = param(ps, 0, 1)-1, param(ps, 1, 1)-1
	case 'A':
		r -= n
	case 'B':
		r += n
	case 'C':
		c += n
	case 'D':
		c -= n
	case 'J':
		switch param(ps, 0, 0) {
		case 0:
			m.clearRect(r, c, r, last, v.ansiAttr)
			if r < scrRows-1 {
				m.clearRect(r+1, 0, scrRows-1, last, v.ansiAttr)
			}
		case 1:
			if r > 0 {
				m.clearRect(0, 0, r-1, last, v.ansiAttr)
			}
			m.clearRect(r, 0, r, c, v.ansiAttr)
		default: // 2: ANSI.SYS also homes the cursor
			m.clearRect(0, 0, scrRows-1, last, v.ansiAttr)
			r, c = 0, 0
		}
	case 'K':
		switch param(ps, 0, 0) {
		case 0:
			m.clearRect(r, c, r, last, v.ansiAttr)
		case 1:
			m.clearRect(r, 0, r, c, v.ansiAttr)
		default:
			m.clearRect(r, 0, r, last, v.ansiAttr)
		}
	case 'm':
		for _, p := range ps {
			v.ansiAttr = applySGR(v.ansiAttr, max(p, 0))
		}
	case 's':
		v.saveRow, v.saveCol = r, c
	case 'u':
		r, c = v.saveRow, v.saveCol
	}
	return clampInt(r, 0, scrRows-1), clampInt(c, 0, last)
}

// applySGR applies SGR parameter p to DOS attribute a. ANSI colour numbers
// map back to DOS through dosToANSI: swapping red and blue is its own
// inverse.
func applySGR(a byte, p int) byte {
	switch {
	case p == 0:
		return defAttr
	case p == 1:
		return a | 0x08
	case p == 5:
		return a | 0x80
	case p == 7:
		return a&0x88 | (a&0x07)<<4 | (a>>4)&0x07
	case p == 22:
		return a &^ 0x08
	case p == 25:
		return a &^ 0x80
	case p >= 30 && p <= 37:
		return a&^0x07 | dosToANSI[p-30]
	case p == 39:
		return a&^0x07 | 0x07
	case p >= 40 && p <= 47:
		return a&^0x70 | dosToANSI[p-40]<<4
	case p == 49:
		return a &^ 0x70
	}
	return a
}
