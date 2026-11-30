package dos

import "github.com/mrdon/twvault/internal/cpu"

// Fixed layout of the DOS data area at dosDataSeg (linear 0500h-0FFFh,
// between the BIOS data area and the first MCB at segment 0100h).
//
//	0000-00FF  reserved for other services (default DTA etc.)
//	0100       CP/M-style entry thunk used by PSP:0005 (MOV AH,CL; INT 21h; RETF)
//	0108       RETF: country info case-map routine
//	0110       critical error flag (InDOS - 1)
//	0111       InDOS flag (INT 21h AH=34h)
//	01FE       first MCB segment (list of lists - 2)
//	0200-02FF  list of lists (INT 21h AH=52h), otherwise zero
const (
	cpmEntryOff    = 0x0100
	caseMapOff     = 0x0108
	critErrOff     = 0x0110
	inDOSOff       = 0x0111
	listOfListsOff = 0x0200
	listOfListsLen = 0x0100
)

// initDOSData writes the fixed DOS data structures.
func (m *Machine) initDOSData() {
	m.writeBytes(dosDataSeg, cpmEntryOff, []byte{0x88, 0xCC, 0xCD, 0x21, 0xCB}) // mov ah,cl; int 21h; retf
	m.CPU.Write8(dosDataSeg, caseMapOff, 0xCB)
	m.CPU.Write8(dosDataSeg, critErrOff, 0)
	m.CPU.Write8(dosDataSeg, inDOSOff, 0)
	m.writeBytes(dosDataSeg, listOfListsOff, make([]byte, listOfListsLen))
	m.CPU.Write16(dosDataSeg, listOfListsOff-2, firstMCBSeg)
}

// fcbName is the result of parsing a file name into FCB form.
type fcbName struct {
	drive     byte     // 0 = default, 1 = A:
	name      [11]byte // 8.3, blank padded
	consumed  int      // bytes of input used
	hasDrive  bool
	hasName   bool
	hasExt    bool
	wildcards bool
	badDrive  bool
}

func isFCBSeparator(ch byte) bool { return strings8(":.;,=+", ch) || ch == ' ' || ch == '\t' }

func isFCBTerminator(ch byte) bool {
	return ch <= ' ' || strings8(`.:;,=+"/\[]<>|`, ch)
}

func strings8(set string, ch byte) bool {
	for i := 0; i < len(set); i++ {
		if set[i] == ch {
			return true
		}
	}
	return false
}

func upper(ch byte) byte {
	if ch >= 'a' && ch <= 'z' {
		return ch - 32
	}
	return ch
}

// parseFCB parses a file name like INT 21h AH=29h. flags bit 0 skips
// leading separators. The caller applies flag bits 1-3 (keep existing
// drive/name/extension when absent).
func parseFCB(s []byte, flags byte) fcbName {
	var f fcbName
	for i := range f.name {
		f.name[i] = ' '
	}
	i := 0
	at := func(j int) byte {
		if j < len(s) {
			return s[j]
		}
		return 0
	}
	for at(i) == ' ' || at(i) == '\t' {
		i++
	}
	if flags&1 != 0 {
		for i < len(s) && isFCBSeparator(s[i]) {
			i++
		}
		for at(i) == ' ' || at(i) == '\t' {
			i++
		}
	}
	if at(i+1) == ':' && at(i) != 0 {
		d := upper(at(i))
		f.hasDrive = true
		f.drive = d - 'A' + 1
		f.badDrive = d != 'C' // only C: exists
		if d < 'A' || d > 'Z' {
			f.drive = 0
		}
		i += 2
	}
	i = f.field(s, i, 0, 8, &f.hasName)
	if at(i) == '.' {
		i = f.field(s, i+1, 8, 3, &f.hasExt)
	}
	f.consumed = i
	return f
}

// field parses one name component into f.name[base:base+width].
func (f *fcbName) field(s []byte, i, base, width int, present *bool) int {
	n := 0
	for i < len(s) && !isFCBTerminator(s[i]) {
		ch := upper(s[i])
		i++
		*present = true
		if ch == '*' {
			for ; n < width; n++ {
				f.name[base+n] = '?'
			}
			f.wildcards = true
			continue
		}
		if n < width {
			if ch == '?' {
				f.wildcards = true
			}
			f.name[base+n] = ch
			n++
		}
	}
	return i
}

// int21ParseFCB implements AH=29h: DS:SI name, ES:DI FCB, AL flags.
func (m *Machine) int21ParseFCB() {
	c := m.CPU
	flags := c.AL()
	ds, si := c.S[cpu.DS], c.R[cpu.SI]
	es, di := c.S[cpu.ES], c.R[cpu.DI]
	f := parseFCB(m.readBytes(ds, si, 128), flags)
	if f.hasDrive || flags&2 == 0 {
		c.Write8(es, di, f.drive)
	}
	if f.hasName || flags&4 == 0 {
		m.writeBytes(es, di+1, f.name[:8])
	}
	if f.hasExt || flags&8 == 0 {
		m.writeBytes(es, di+9, f.name[8:])
	}
	c.R[cpu.SI] = si + uint16(f.consumed)
	switch {
	case f.badDrive:
		c.SetAL(0xFF)
	case f.wildcards:
		c.SetAL(1)
	default:
		c.SetAL(0)
	}
}
