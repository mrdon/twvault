package dos

import (
	"github.com/mrdon/twvault/internal/cpu"
)

// dosLineMax is the longest line a cooked console read accepts (DOS uses a
// 128-byte buffer: 127 characters plus the CR).
const dosLineMax = 127

// conState is the console and video state embedded in Machine as m.con.
type conState struct {
	edit      lineEditor // partial line for consoleRead (handle 0 reads)
	edit0A    lineEditor // partial line for INT 21h AH=0Ah
	pending   []byte     // completed cooked line not yet returned by consoleRead
	swallowLF bool       // drop an LF/NUL that directly follows a consumed CR
	video     videoState
}

// lineEditor holds a line being typed across retries of a blocking read.
type lineEditor struct {
	buf []byte
}

// conGet takes one keystroke from the console input. A LF or NUL that
// directly follows a CR (terminals and telnet send CR LF / CR NUL for Enter)
// is dropped so it doesn't show up as a second keystroke. An extended key
// reads as 0, then its scan code, as in DOS.
func (m *Machine) conGet() (byte, bool) {
	in := m.local.In
	if in == nil {
		return 0, false
	}
	m.swallowLF(in)
	b, ok := in.get()
	if !ok {
		return 0, false
	}
	m.con.swallowLF = b == '\r'
	m.idle.reset()
	return b, true
}

// swallowLF drops the LF/NUL of a CR LF / CR NUL pair once it arrives.
func (m *Machine) swallowLF(in *Input) {
	if m.con.swallowLF && in.dropPlainIf(func(b byte) bool { return b == '\n' || b == 0 }) {
		m.con.swallowLF = false
	}
}

// conPeek reports the next keystroke without consuming it.
func (m *Machine) conPeek() (byte, bool) {
	in := m.local.In
	if in == nil {
		return 0, false
	}
	m.swallowLF(in)
	return in.peek()
}

// conFlush discards type-ahead.
func (m *Machine) conFlush() {
	in := m.local.In
	if in == nil {
		return
	}
	for {
		if _, ok := in.get(); !ok {
			return
		}
	}
}

// waitKey is called when a blocking console read finds no input: it puts
// the remote cursor where the program thinks it is, then retries the trap.
func (m *Machine) waitKey() {
	m.videoSyncCursor()
	m.retry()
}

// int21Console handles the DOS character I/O functions.
func (m *Machine) int21Console(ah byte) bool {
	c := m.CPU
	switch ah {
	case 0x01: // read with echo
		b, ok := m.conGet()
		if !ok {
			m.waitKey()
			return true
		}
		m.consoleWrite([]byte{b})
		c.SetAL(b)
	case 0x02: // write DL
		m.consoleWrite([]byte{c.Reg8(2)})
	case 0x06: // direct console I/O
		dl := c.Reg8(2)
		if dl != 0xFF {
			m.consoleWrite([]byte{dl})
			c.SetAL(dl)
			return true
		}
		b, ok := m.conGet()
		if !ok {
			m.idle.poll(m.Console.In)
			c.SetAL(0)
			c.SetZF(true)
			return true
		}
		c.SetAL(b)
		c.SetZF(false)
	case 0x07, 0x08: // read without echo
		b, ok := m.conGet()
		if !ok {
			m.waitKey()
			return true
		}
		c.SetAL(b)
	case 0x09: // write $-terminated string at DS:DX
		ds, dx := c.S[cpu.DS], c.R[cpu.DX]
		var out []byte
		for i := 0; i < 0x10000; i++ {
			b := c.Read8(ds, dx+uint16(i))
			if b == '$' {
				break
			}
			out = append(out, b)
		}
		m.consoleWrite(out)
		c.SetAL('$')
	case 0x0A:
		m.bufferedInput()
	case 0x0B: // input status
		if _, ok := m.conPeek(); ok {
			c.SetAL(0xFF)
		} else {
			m.idle.poll(m.Console.In)
			c.SetAL(0)
		}
	case 0x0C: // flush input, then run the function in AL
		m.conFlush()
		m.con.edit0A.buf = nil
		sub := c.AL()
		switch sub {
		case 0x01, 0x06, 0x07, 0x08, 0x0A:
			// Rewrite AH so a retry of a blocking subfunction re-runs it
			// directly instead of flushing again.
			c.SetAH(sub)
			return m.int21Console(sub)
		}
		c.SetAL(0)
	default:
		return false
	}
	return true
}

// bufferedInput is INT 21h AH=0Ah: DS:DX -> [max][count][chars...CR].
func (m *Machine) bufferedInput() {
	c := m.CPU
	ds, dx := c.S[cpu.DS], c.R[cpu.DX]
	maxLen := int(c.Read8(ds, dx))
	if maxLen == 0 {
		return
	}
	if !m.editLine(&m.con.edit0A, maxLen-1) {
		m.waitKey()
		return
	}
	line := m.con.edit0A.buf
	m.con.edit0A.buf = nil
	m.writeBytes(ds, dx+2, line)
	c.Write8(ds, dx+2+uint16(len(line)), '\r')
	c.Write8(ds, dx+1, byte(len(line)))
}

// editLine feeds available keystrokes into e, echoing them, until Enter.
// It returns true once a line is complete (e.buf holds it, without CR).
func (m *Machine) editLine(e *lineEditor, maxChars int) bool {
	var echo []byte
	defer func() {
		if len(echo) > 0 {
			m.consoleWrite(echo)
		}
	}()
	for {
		b, ok := m.conGet()
		if !ok {
			return false
		}
		switch {
		case b == 0: // extended key: ignored, scan code and all
			m.local.In.dropScan()
		case b == '\r' || b == '\n':
			echo = append(echo, '\r', '\n')
			return true
		case b == 0x08 || b == 0x7F:
			if n := len(e.buf); n > 0 {
				if e.buf[n-1] == 0x1A {
					echo = append(echo, "\b \b"...) // "^Z" is two cells wide
				}
				e.buf = e.buf[:n-1]
				echo = append(echo, "\b \b"...)
			}
		case b == 0x1A: // Ctrl-Z: stored (EOF marker), echoed as ^Z
			if len(e.buf) < maxChars {
				e.buf = append(e.buf, b)
				echo = append(echo, '^', 'Z')
			}
		case b < 0x20:
			// Other control keys (ESC, arrows' lead-in, tab...) are ignored.
		default:
			if len(e.buf) < maxChars {
				e.buf = append(e.buf, b)
				echo = append(echo, b)
			}
		}
	}
}

// consoleWrite sends program output to the user's terminal. The bytes are
// also rendered into the local screen model (as ANSI.SYS would) so Screen()
// and BIOS cursor queries agree with what the user sees.
func (m *Machine) consoleWrite(p []byte) {
	if len(p) == 0 {
		return
	}
	if m.local.Out != nil && m.scrape == nil {
		m.local.Out.Write(p)
	}
	m.renderANSI(p)
}

// consoleRead performs a cooked (line-buffered, echoed) read of up to max
// bytes from the console, as DOS does for handle 0 when it's the console.
// If a full line isn't available yet it returns ready=false; the caller
// must then call m.retry() and return.
func (m *Machine) consoleRead(max int) (data []byte, ready bool) {
	if max <= 0 {
		return nil, true
	}
	if len(m.con.pending) == 0 {
		if !m.editLine(&m.con.edit, dosLineMax) {
			m.videoSyncCursor()
			return nil, false
		}
		m.con.pending = append(m.con.edit.buf, '\r', '\n')
		m.con.edit.buf = nil
	}
	n := min(max, len(m.con.pending))
	data = append([]byte(nil), m.con.pending[:n]...)
	m.con.pending = m.con.pending[n:]
	return data, true
}
