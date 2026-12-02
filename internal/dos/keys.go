package dos

import (
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"
)

// This file turns what a modern terminal sends for a keypress into the
// keystroke a PC keyboard would have produced: a BIOS key word with the
// scan code in the high byte and the ASCII code (0 for extended keys such
// as arrows and function keys) in the low byte. Local programs (sysop
// editors and the like) read these through INT 16h, or through DOS as a 0
// followed by the scan code.

// Key words for common keys.
const (
	KeyEnter     uint16 = 0x1C0D
	KeyEsc       uint16 = 0x011B
	KeyBackspace uint16 = 0x0E08
	KeyTab       uint16 = 0x0F09
	KeyShiftTab  uint16 = 0x0F00
	KeyUp        uint16 = 0x4800
	KeyDown      uint16 = 0x5000
	KeyLeft      uint16 = 0x4B00
	KeyRight     uint16 = 0x4D00
	KeyHome      uint16 = 0x4700
	KeyEnd       uint16 = 0x4F00
	KeyPgUp      uint16 = 0x4900
	KeyPgDn      uint16 = 0x5100
	KeyIns       uint16 = 0x5200
	KeyDel       uint16 = 0x5300
	KeyF1        uint16 = 0x3B00 // F2..F10 follow: 3C00..4400
)

// asciiScan is the US keyboard scan code of each printable character.
var asciiScan = func() [128]byte {
	var t [128]byte
	rows := []struct {
		scan        byte
		plain, shft string
	}{
		{0x02, "1234567890-=", "!@#$%^&*()_+"},
		{0x10, "qwertyuiop[]", "QWERTYUIOP{}"},
		{0x1E, "asdfghjkl;'`", "ASDFGHJKL:\"~"},
		{0x2C, "zxcvbnm,./", "ZXCVBNM<>?"},
	}
	for _, r := range rows {
		for i := range len(r.plain) {
			t[r.plain[i]] = r.scan + byte(i)
			t[r.shft[i]] = r.scan + byte(i)
		}
	}
	t['\\'], t['|'], t[' '] = 0x2B, 0x2B, 0x39
	return t
}()

// asciiKey is the key word for a single byte typed on its own.
func asciiKey(b byte) uint16 {
	switch {
	case b == 0x0D:
		return KeyEnter
	case b == 0x0A:
		return 0x1C0A // Ctrl-Enter
	case b == 0x08 || b == 0x7F:
		return KeyBackspace
	case b == 0x09:
		return KeyTab
	case b == 0x1B:
		return KeyEsc
	case b == 0x00:
		return 0x0300 // Ctrl-@
	case b >= 0x01 && b <= 0x1A: // Ctrl-letter
		return uint16(asciiScan['a'+b-1])<<8 | uint16(b)
	case b == 0x1C:
		return 0x2B1C
	case b == 0x1D:
		return 0x1B1D
	case b == 0x1E:
		return 0x071E
	case b == 0x1F:
		return 0x0C1F
	case b < 0x80:
		return uint16(asciiScan[b])<<8 | uint16(b)
	}
	return uint16(b) // CP437 graphics/accented characters have no scan code
}

// keyWord is the key word for a plain byte queued with Input.Write.
// Printable bytes keep scan code 0 (as they always have here); control
// keys get the scan code of the key that types them.
func keyWord(b byte) uint16 {
	if b >= 0x20 {
		return uint16(b)
	}
	return asciiKey(b)&0xFF00 | uint16(b)
}

// biosKey adapts a key word for INT 16h function ah: the original
// (non-extended) functions 00h/01h report grey-key E0 prefixes as 00.
func biosKey(k uint16, ah byte) uint16 {
	if (ah == 0x00 || ah == 0x01) && k&0xFF == 0xE0 && k>>8 != 0 {
		return k &^ 0xFF
	}
	return k
}

// altKey is Alt plus a printable character, or 0 if there's no such key.
func altKey(b byte) uint16 {
	switch {
	case b >= '1' && b <= '9':
		return uint16(0x78+b-'1') << 8
	case b == '0':
		return 0x8100
	case b == '-':
		return 0x8200
	case b == '=':
		return 0x8300
	case b == 0x7F || b == 0x08:
		return 0x0E00
	case b == 0x0D:
		return 0x1C00
	case b == 0x09:
		return 0xA500
	case b < 0x80 && (b|0x20 >= 'a' && b|0x20 <= 'z' || b == '[' || b == ']' || b == ';' || b == '\'' || b == '`' || b == '\\' || b == ',' || b == '.' || b == '/'):
		return uint16(asciiScan[b]) << 8
	}
	return 0
}

// Modifier bits, from xterm's "1;n" parameter (n-1).
const (
	modShift = 1
	modAlt   = 2
	modCtrl  = 4
)

// navKey holds the scan codes of a grey key: plain, Ctrl and Alt.
type navKey struct{ plain, ctrl, alt byte }

var (
	navUp    = navKey{0x48, 0x8D, 0x98}
	navDown  = navKey{0x50, 0x91, 0xA0}
	navRight = navKey{0x4D, 0x74, 0x9D}
	navLeft  = navKey{0x4B, 0x73, 0x9B}
	navHome  = navKey{0x47, 0x77, 0x97}
	navEnd   = navKey{0x4F, 0x75, 0x9F}
	navPgUp  = navKey{0x49, 0x84, 0x99}
	navPgDn  = navKey{0x51, 0x76, 0xA1}
	navIns   = navKey{0x52, 0x92, 0xA2}
	navDel   = navKey{0x53, 0x93, 0xA3}
)

func (k navKey) word(mod int) uint16 {
	switch {
	case mod&modCtrl != 0:
		return uint16(k.ctrl) << 8
	case mod&modAlt != 0:
		return uint16(k.alt) << 8
	}
	return uint16(k.plain) << 8
}

// fnKey is function key n (1-12) with modifiers.
func fnKey(n, mod int) uint16 {
	if n > 10 {
		base := 0x85 + n - 11 // F11 85, F12 86; then shift/ctrl/alt in pairs
		switch {
		case mod&modAlt != 0:
			base += 6
		case mod&modCtrl != 0:
			base += 4
		case mod&modShift != 0:
			base += 2
		}
		return uint16(base) << 8
	}
	base := 0x3B
	switch {
	case mod&modAlt != 0:
		base = 0x68
	case mod&modCtrl != 0:
		base = 0x5E
	case mod&modShift != 0:
		base = 0x54
	}
	return uint16(base+n-1) << 8
}

// KeyDecoder translates a terminal's input bytes into BIOS key words. It
// understands the xterm, VT220, rxvt and Linux console sequences for the
// cursor, editing and function keys (with Shift/Ctrl/Alt modifiers), ESC
// followed by a key as Alt+key, and UTF-8 text (as CP437). Sequences split
// across reads are held until they complete; call Flush when no more input
// has arrived for a short while so a lone Esc is delivered.
//
// Mouse reports (xterm SGR mode, which the mouse driver turns on) are
// collected apart from keys: take them with TakeMouse.
type KeyDecoder struct {
	pend    []byte
	mice    []MouseEvent
	buttons byte // held, as the reports so far have them
}

// TakeMouse returns the mouse reports decoded since the last call.
func (d *KeyDecoder) TakeMouse() []MouseEvent {
	m := d.mice
	d.mice = nil
	return m
}

// Feed decodes p, returning the complete keystrokes.
func (d *KeyDecoder) Feed(p []byte) []uint16 {
	d.pend = append(d.pend, p...)
	var out []uint16
	for len(d.pend) > 0 {
		if n := d.mouse(d.pend); n != 0 {
			if n < 0 {
				break // incomplete: wait for more
			}
			d.pend = d.pend[n:]
			continue
		}
		keys, n := decodeKey(d.pend, false)
		if n == 0 {
			break // incomplete: wait for more
		}
		out = append(out, keys...)
		d.pend = d.pend[n:]
	}
	if len(d.pend) == 0 {
		d.pend = nil
	}
	return out
}

// Pending reports whether an incomplete sequence is being held.
func (d *KeyDecoder) Pending() bool { return len(d.pend) > 0 }

// Flush decodes whatever is held as if no more bytes will follow: a lone
// ESC becomes the Esc key.
func (d *KeyDecoder) Flush() []uint16 {
	var out []uint16
	for len(d.pend) > 0 {
		if n := d.mouse(d.pend); n != 0 {
			if n < 0 {
				break // a cut-off report: drop it
			}
			d.pend = d.pend[n:]
			continue
		}
		keys, n := decodeKey(d.pend, true)
		out = append(out, keys...)
		d.pend = d.pend[n:]
	}
	d.pend = nil
	return out
}

// decodeKey decodes the key at the start of p and how many bytes it used;
// n == 0 means p holds only the start of a sequence. With final set, an
// incomplete sequence is decoded as best it can be instead.
func decodeKey(p []byte, final bool) (keys []uint16, n int) {
	b := p[0]
	switch {
	case b == 0x1B:
		return decodeEsc(p, final)
	case b >= 0x80:
		if !utf8.FullRune(p) && !final {
			return nil, 0
		}
		r, size := utf8.DecodeRune(p)
		if r == utf8.RuneError {
			return nil, size
		}
		if c, ok := charmap.CodePage437.EncodeRune(r); ok {
			return []uint16{asciiKey(c)}, size
		}
		return nil, size
	}
	return []uint16{asciiKey(b)}, 1
}

func decodeEsc(p []byte, final bool) ([]uint16, int) {
	if len(p) < 2 {
		if final {
			return []uint16{KeyEsc}, 1
		}
		return nil, 0
	}
	switch p[1] {
	case '[':
		return decodeCSI(p, final)
	case 'O':
		if len(p) < 3 {
			if final {
				return []uint16{altKey('o')}, 2
			}
			return nil, 0
		}
		if k := ss3Key(p[2]); k != 0 {
			return []uint16{k}, 3
		}
		return []uint16{altKey('o')}, 2
	case 0x1B:
		return []uint16{KeyEsc}, 1
	}
	if k := altKey(p[1]); k != 0 {
		return []uint16{k}, 2
	}
	return []uint16{KeyEsc}, 1
}

// ss3Key decodes ESC O x (application cursor/keypad mode, xterm F1-F4).
func ss3Key(x byte) uint16 {
	switch x {
	case 'A':
		return KeyUp
	case 'B':
		return KeyDown
	case 'C':
		return KeyRight
	case 'D':
		return KeyLeft
	case 'H':
		return KeyHome
	case 'F':
		return KeyEnd
	case 'P', 'Q', 'R', 'S':
		return fnKey(int(x-'P')+1, 0)
	case 'M':
		return KeyEnter
	}
	return 0
}

// decodeCSI decodes ESC [ params final.
func decodeCSI(p []byte, final bool) ([]uint16, int) {
	i := 2
	for i < len(p) && (p[i] >= '0' && p[i] <= '9' || p[i] == ';') {
		i++
	}
	if i >= len(p) {
		if final {
			return []uint16{altKey('[')}, 2
		}
		return nil, 0
	}
	ps := csiParams(p[2:i])
	end := p[i]
	n := i + 1
	if end == '[' && i == 2 { // Linux console F1-F5: ESC [ [ A..E
		if len(p) < 4 {
			if final {
				return []uint16{altKey('[')}, 2
			}
			return nil, 0
		}
		if p[3] >= 'A' && p[3] <= 'E' {
			return []uint16{fnKey(int(p[3]-'A')+1, 0)}, 4
		}
		return nil, 4
	}
	mod := max(param(ps, 1, 1), 1) - 1
	var k uint16
	switch end {
	case 'A':
		k = navUp.word(mod)
	case 'B':
		k = navDown.word(mod)
	case 'C':
		k = navRight.word(mod)
	case 'D':
		k = navLeft.word(mod)
	case 'H':
		k = navHome.word(mod)
	case 'F':
		k = navEnd.word(mod)
	case 'Z':
		k = KeyShiftTab
	case 'P', 'Q', 'R', 'S':
		k = fnKey(int(end-'P')+1, mod)
	case '~':
		k = tildeKey(param(ps, 0, 0), mod)
	}
	if k == 0 {
		return nil, n // unknown sequence: swallow it
	}
	return []uint16{k}, n
}

// tildeKey decodes ESC [ n ~ (VT220 editing and function keys).
func tildeKey(n, mod int) uint16 {
	switch n {
	case 1, 7:
		return navHome.word(mod)
	case 2:
		return navIns.word(mod)
	case 3:
		return navDel.word(mod)
	case 4, 8:
		return navEnd.word(mod)
	case 5:
		return navPgUp.word(mod)
	case 6:
		return navPgDn.word(mod)
	case 11, 12, 13, 14, 15:
		return fnKey(n-10, mod)
	case 17, 18, 19, 20, 21:
		return fnKey(n-11, mod)
	case 23, 24:
		return fnKey(n-12, mod)
	}
	return 0
}

// mouse decodes an SGR mouse report, ESC [ < b ; col ; row then M (press
// or motion) or m (release), at the start of p. It returns how many bytes
// it used: 0 if p does not start with one, -1 if it is incomplete.
// Wheel reports only move the mouse.
func (d *KeyDecoder) mouse(p []byte) int {
	const pre = "\x1b[<"
	if len(p) < len(pre) || string(p[:len(pre)]) != pre {
		return 0
	}
	i := len(pre)
	for i < len(p) && (p[i] >= '0' && p[i] <= '9' || p[i] == ';') {
		i++
	}
	if i >= len(p) {
		return -1
	}
	if p[i] != 'M' && p[i] != 'm' {
		return i + 1 // not a mouse report after all: swallow it
	}
	ps := csiParams(p[len(pre):i])
	b, col, row := param(ps, 0, 0), param(ps, 1, 1), param(ps, 2, 1)
	if b&64 == 0 && b&32 == 0 || p[i] == 'm' { // a press or release
		// Report bits: 0 left, 1 middle, 2 right; the driver's: left,
		// right, middle.
		bit := [4]byte{1, 4, 2, 0}[b&3]
		if p[i] == 'M' {
			d.buttons |= bit
		} else {
			d.buttons &^= bit
		}
	}
	d.mice = append(d.mice, MouseEvent{Col: col - 1, Row: row - 1, Buttons: d.buttons})
	return i + 1
}

// FeedTo decodes p and queues its keys and mouse reports on in.
func (d *KeyDecoder) FeedTo(in *Input, p []byte) {
	in.WriteKeys(d.Feed(p)...)
	d.mouseTo(in)
}

// FlushTo flushes (see Flush) onto in.
func (d *KeyDecoder) FlushTo(in *Input) {
	in.WriteKeys(d.Flush()...)
	d.mouseTo(in)
}

func (d *KeyDecoder) mouseTo(in *Input) {
	for _, e := range d.TakeMouse() {
		in.WriteMouse(e)
	}
}
