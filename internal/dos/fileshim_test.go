package dos

import (
	"io"
	"os"
	"strings"

	"github.com/mrdon/twvault/internal/cpu"
)

// fileShim is a minimal test-only stand-in for the file services so the
// smoke trace can get past opening the overlay file. It is NOT the real
// implementation (that belongs to the file agent).
type fileShim struct {
	m     *Machine
	files map[uint16]*os.File
	next  uint16
	out   strings.Builder
}

func newFileShim(m *Machine) *fileShim {
	return &fileShim{m: m, files: map[uint16]*os.File{}, next: 5}
}

// handle emulates the INT 21h call at the current stub if it's a file
// function, performing the stub's RETF 2. It returns false otherwise.
func (s *fileShim) handle() bool {
	c := s.m.CPU
	ok := true
	setErr := func(code uint16) { c.R[cpu.AX] = code; c.SetCF(true) }
	c.SetCF(false)
	switch c.AH() {
	case 0x19:
		c.SetAL(2)
	case 0x1A:
		s.m.dta = [2]uint16{c.S[cpu.DS], c.R[cpu.DX]}
	case 0x2F:
		c.S[cpu.ES], c.R[cpu.BX] = s.m.dta[0], s.m.dta[1]
	case 0x0E:
		c.SetAL(26)
	case 0x47:
		s.m.writeBytes(c.S[cpu.DS], c.R[cpu.SI], append([]byte(s.m.FS.Cwd()), 0))
	case 0x3C, 0x3D:
		name := s.m.asciiz(c.S[cpu.DS], c.R[cpu.DX])
		flag := os.O_RDWR
		if c.AH() == 0x3C {
			flag |= os.O_CREATE | os.O_TRUNC
		}
		f, err := os.OpenFile(s.m.FS.Resolve(name), flag, 0o644)
		if err != nil {
			setErr(2)
			break
		}
		s.files[s.next] = f
		c.R[cpu.AX] = s.next
		s.next++
	case 0x3E:
		if f := s.files[c.R[cpu.BX]]; f != nil {
			f.Close()
			delete(s.files, c.R[cpu.BX])
		}
	case 0x3F:
		f := s.files[c.R[cpu.BX]]
		if f == nil {
			c.R[cpu.AX] = 0
			break
		}
		buf := make([]byte, c.R[cpu.CX])
		n, _ := io.ReadFull(f, buf)
		s.m.writeBytes(c.S[cpu.DS], c.R[cpu.DX], buf[:n])
		c.R[cpu.AX] = uint16(n)
	case 0x40:
		p := s.m.readBytes(c.S[cpu.DS], c.R[cpu.DX], int(c.R[cpu.CX]))
		if f := s.files[c.R[cpu.BX]]; f != nil {
			f.Write(p)
		} else {
			s.out.Write(p)
		}
		c.R[cpu.AX] = c.R[cpu.CX]
	case 0x42:
		f := s.files[c.R[cpu.BX]]
		if f == nil {
			setErr(6)
			break
		}
		pos, _ := f.Seek(int64(c.R[cpu.CX])<<16|int64(c.R[cpu.DX]), int(c.AL()))
		c.R[cpu.DX], c.R[cpu.AX] = uint16(pos>>16), uint16(pos)
	case 0x44:
		if c.AL() != 0 {
			setErr(1)
		} else if c.R[cpu.BX] < 5 {
			c.R[cpu.DX] = 0x80D3
		} else {
			c.R[cpu.DX] = 0x0002
		}
	default:
		ok = false
	}
	if ok {
		c.IP = c.Pop()
		c.S[cpu.CS] = c.Pop()
		c.R[cpu.SP] += 2
	}
	return ok
}

func (s *fileShim) close() {
	for _, f := range s.files {
		f.Close()
	}
}

// screenText returns the CGA text screen at B800 as lines.
func screenText(m *Machine) string {
	var b strings.Builder
	for row := 0; row < 25; row++ {
		line := make([]byte, 80)
		for col := range line {
			ch := m.CPU.Read8(0xB800, uint16((row*80+col)*2))
			if ch < ' ' {
				ch = ' '
			}
			line[col] = ch
		}
		if t := strings.TrimRight(string(line), " "); t != "" {
			b.WriteString(t + "\n")
		}
	}
	return b.String()
}
