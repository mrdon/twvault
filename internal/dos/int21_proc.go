package dos

import (
	"encoding/binary"
	"time"

	"github.com/mrdon/twvault/internal/cpu"
	"github.com/mrdon/twvault/internal/log"
)

// DOS error codes used by the process/memory services.
const (
	errInvalidFunction = 0x01
	errFileNotFound    = 0x02
	errNoMemory        = 0x08
	errBadMemBlock     = 0x09
)

// int21Process handles process control, memory, vectors and the
// miscellaneous system services. It returns false for functions it
// doesn't own.
func (m *Machine) int21Process(ah byte) bool {
	c := m.CPU
	switch ah {
	case 0x00:
		m.exit(0)
	case 0x0D: // disk reset
	case 0x25:
		c.Write16(0, uint16(c.AL())*4, c.R[cpu.DX])
		c.Write16(0, uint16(c.AL())*4+2, c.S[cpu.DS])
	case 0x35:
		c.R[cpu.BX] = c.Read16(0, uint16(c.AL())*4)
		c.S[cpu.ES] = c.Read16(0, uint16(c.AL())*4+2)
	case 0x29:
		m.int21ParseFCB()
	case 0x31, 0x4C:
		m.exit(c.AL())
	case 0x48, 0x49, 0x4A:
		m.int21Memory(ah)
	case 0x4B:
		if c.AL() == 3 {
			m.int21LoadOverlay()
			break
		}
		if m.execShell() {
			break
		}
		log.Warn("int21 exec not supported", "path", m.asciiz(c.S[cpu.DS], c.R[cpu.DX]), "al", c.AL())
		m.dosError(errFileNotFound)
	case 0x4D:
		c.R[cpu.AX] = 0
	case 0x50:
		m.psp = c.R[cpu.BX]
	case 0x51, 0x62:
		c.R[cpu.BX] = m.psp
	case 0x52:
		c.Write16(dosDataSeg, listOfListsOff-2, firstMCBSeg)
		c.S[cpu.ES], c.R[cpu.BX] = dosDataSeg, listOfListsOff
	case 0x34:
		c.S[cpu.ES], c.R[cpu.BX] = dosDataSeg, inDOSOff
	case 0x58:
		m.int21AllocStrategy()
	case 0x59:
		c.R[cpu.AX] = 0
		c.R[cpu.BX] = 0x0104 // class 1 (out of resource), action 4 (abort)
		c.SetReg8(5, 1)      // CH: locus unknown
	case 0x5D, 0x5E, 0x5F, 0x63, 0x65: // network, DBCS, extended country
		m.dosError(errInvalidFunction)
	default:
		return m.int21System(ah)
	}
	return true
}

// int21Memory implements AH=48h allocate, 49h free and 4Ah resize.
func (m *Machine) int21Memory(ah byte) {
	c := m.CPU
	switch ah {
	case 0x48:
		seg, largest, ok := m.allocate(c.R[cpu.BX], m.psp)
		if !ok {
			c.R[cpu.BX] = largest
			m.dosError(errNoMemory)
			return
		}
		c.R[cpu.AX] = seg
	case 0x49:
		if !m.validBlock(c.S[cpu.ES]) || !m.free(c.S[cpu.ES]) {
			m.dosError(errBadMemBlock)
			return
		}
	case 0x4A:
		if !m.validBlock(c.S[cpu.ES]) {
			m.dosError(errBadMemBlock)
			return
		}
		max, ok := m.resize(c.S[cpu.ES], c.R[cpu.BX])
		if !ok {
			c.R[cpu.BX] = max
			m.dosError(errNoMemory)
			return
		}
		if c.S[cpu.ES] == m.psp {
			b, _ := m.readMCB(m.psp - 1)
			c.Write16(m.psp, 0x02, m.psp+b.size)
		}
	}
	m.dosOK()
}

// validBlock reports whether seg is the data segment of a block in the chain.
func (m *Machine) validBlock(seg uint16) bool {
	for _, b := range m.mcbs() {
		if b.seg+1 == seg {
			return true
		}
	}
	return false
}

func (m *Machine) int21AllocStrategy() {
	c := m.CPU
	switch c.AL() {
	case 0x00, 0x02:
		c.R[cpu.AX] = 0 // first fit / UMBs not linked
	case 0x01, 0x03:
	default:
		m.dosError(errInvalidFunction)
		return
	}
	m.dosOK()
}

// int21System handles date/time, version, flags and country services.
func (m *Machine) int21System(ah byte) bool {
	c := m.CPU
	switch ah {
	case 0x2A:
		now := time.Now()
		c.R[cpu.CX] = uint16(now.Year())
		c.SetReg8(6, byte(now.Month())) // DH
		c.SetReg8(2, byte(now.Day()))   // DL
		c.SetAL(byte(now.Weekday()))
	case 0x2B, 0x2D:
		// Setting the date/time is refused. This also makes the DESQview
		// install check (AX=2B01 CX='DE' DX='SQ') report "not present".
		c.SetAL(0xFF)
	case 0x2C:
		now := time.Now()
		c.SetReg8(5, byte(now.Hour()))   // CH
		c.SetReg8(1, byte(now.Minute())) // CL
		c.SetReg8(6, byte(now.Second())) // DH
		c.SetReg8(2, byte(now.Nanosecond()/10_000_000))
	case 0x2E:
		m.verifyOn = c.AL() != 0
	case 0x54:
		c.SetAL(boolByte(m.verifyOn))
	case 0x30:
		c.R[cpu.AX] = 0x0005 // DOS 5.0
		c.R[cpu.BX], c.R[cpu.CX] = 0, 0
	case 0x33:
		m.int21Break()
	case 0x37:
		switch c.AL() {
		case 0x00:
			c.SetAL(0)
			c.SetReg8(2, '/')
		case 0x01:
			c.SetAL(0)
		default:
			c.SetAL(0xFF)
		}
	case 0x38:
		m.int21Country()
	case 0x66:
		c.R[cpu.BX], c.R[cpu.DX] = 437, 437
		m.dosOK()
	default:
		return false
	}
	return true
}

func boolByte(b bool) byte {
	if b {
		return 1
	}
	return 0
}

// int21Break implements AH=33h (ctrl-break flag, boot drive, true version).
func (m *Machine) int21Break() {
	c := m.CPU
	switch c.AL() {
	case 0x00:
		c.SetReg8(2, boolByte(m.breakOn))
	case 0x01:
		m.breakOn = c.Reg8(2) != 0
	case 0x02:
		old := m.breakOn
		m.breakOn = c.Reg8(2) != 0
		c.SetReg8(2, boolByte(old))
	case 0x05:
		c.SetReg8(2, 3) // booted from C:
	case 0x06:
		c.R[cpu.BX], c.R[cpu.DX] = 0x0005, 0
	default:
		c.SetAL(0xFF)
	}
}

// int21Country implements AH=38h: US country info at DS:DX.
func (m *Machine) int21Country() {
	c := m.CPU
	if c.R[cpu.DX] == 0xFFFF { // set country
		m.dosOK()
		return
	}
	info := make([]byte, 34)
	// +00 date format 0 (USA, m-d-y)
	copy(info[0x02:], "$")
	copy(info[0x07:], ",")
	copy(info[0x09:], ".")
	copy(info[0x0B:], "-")
	copy(info[0x0D:], ":")
	info[0x0F] = 0 // currency symbol precedes value, no space
	info[0x10] = 2 // digits after decimal
	info[0x11] = 0 // 12-hour clock
	binary.LittleEndian.PutUint16(info[0x12:], caseMapOff)
	binary.LittleEndian.PutUint16(info[0x14:], dosDataSeg)
	copy(info[0x16:], ",")
	m.writeBytes(c.S[cpu.DS], c.R[cpu.DX], info)
	c.R[cpu.BX] = 1
	c.R[cpu.AX] = 1
	m.dosOK()
}
