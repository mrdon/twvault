package dos

import (
	"encoding/binary"
	"fmt"

	"github.com/mrdon/twvault/internal/cpu"
	"github.com/mrdon/twvault/internal/log"
)

// fossilLocal handles the FOSSIL functions that act on the local (sysop)
// keyboard and screen, plus reboot. It reports whether ah was one of them.
func (m *Machine) fossilLocal(ah byte) bool {
	c := m.CPU
	in := m.local.In
	switch ah {
	case 0x0D: // keyboard read without wait (non-destructive)
		var b byte
		ok := false
		if in != nil {
			b, ok = in.peek()
		}
		if !ok {
			m.idle.poll(m.Console.In)
			c.R[cpu.AX] = 0xFFFF
			return true
		}
		c.R[cpu.AX] = keyWord(b)
	case 0x0E: // keyboard read with wait
		var b byte
		ok := false
		if in != nil {
			b, ok = in.get()
		}
		if !ok {
			m.retry()
			return true
		}
		c.R[cpu.AX] = keyWord(b)
	case 0x11: // set cursor (DH row, DL column)
		m.setCursor(int(c.Reg8(6)), int(c.Reg8(2)))
	case 0x12: // read cursor
		r, col := m.cursor()
		c.R[cpu.DX] = uint16(r)<<8 | uint16(col)
	case 0x13: // ANSI write to the local screen
		m.consoleWrite([]byte{c.AL()})
	case 0x15: // BIOS write to the local screen
		m.teletype(c.AL(), -1)
	case 0x17:
		log.Info("fossil: reboot requested (ignored)", "al", c.AL())
	default:
		return false
	}
	return true
}

// fossilInfo is AH=1Bh: copy the driver info structure to ES:DI (at most
// CX bytes) and return the byte count in AX.
func (m *Machine) fossilInfo() {
	c := m.CPU
	ifree := fossilBufLen
	if port0, _ := m.portArg(); port0 {
		n := 0
		if m.Console.In != nil {
			n = m.Console.In.buffered()
		}
		if m.uart.rbrFull {
			n++
		}
		ifree = max(fossilBufLen-n, 0)
	}
	le := binary.LittleEndian
	info := make([]byte, 19)
	le.PutUint16(info[0:], uint16(len(info))) // strsiz
	info[2], info[3] = fossilRev, 1           // majver, minver
	le.PutUint16(info[4:], fossilIDOff)       // ident (far pointer)
	le.PutUint16(info[6:], stubSeg)
	le.PutUint16(info[8:], fossilBufLen) // ibufr
	le.PutUint16(info[10:], uint16(ifree))
	le.PutUint16(info[12:], fossilBufLen) // obufr
	le.PutUint16(info[14:], fossilBufLen) // ofree: output is never queued
	info[16], info[17] = scrCols, scrRows
	info[18] = m.com.baud
	n := min(int(c.R[cpu.CX]), len(info))
	m.writeBytes(c.S[cpu.ES], c.R[cpu.DI], info[:n])
	c.R[cpu.AX] = uint16(n)
}

// fossilTickChain is AH=16h: add (AL=1) or delete (AL=0) the far function
// ES:DX in the timer tick chain. The chain is a generated routine on INT
// 1Ch that far-calls each entry and then jumps to the previous handler.
func (m *Machine) fossilTickChain() {
	c := m.CPU
	f := &m.com
	ent := [2]uint16{c.S[cpu.ES], c.R[cpu.DX]}
	al := c.AL()
	c.R[cpu.AX] = 0xFFFF
	switch al {
	case 1:
		if len(f.ticks) >= fossilMaxTick {
			return
		}
		if len(f.ticks) == 0 && !m.tickChainHooked() {
			f.old1C = [2]uint16{c.Read16(0, 0x1C*4+2), c.Read16(0, 0x1C*4)}
			c.Write16(0, 0x1C*4, fossilTickOff)
			c.Write16(0, 0x1C*4+2, stubSeg)
		}
		f.ticks = append(f.ticks, ent)
	case 0:
		i := -1
		for j, e := range f.ticks {
			if e == ent {
				i = j
				break
			}
		}
		if i < 0 {
			return
		}
		f.ticks = append(f.ticks[:i], f.ticks[i+1:]...)
		if len(f.ticks) == 0 && m.tickChainHooked() {
			c.Write16(0, 0x1C*4, f.old1C[1])
			c.Write16(0, 0x1C*4+2, f.old1C[0])
		}
	default:
		return
	}
	m.writeTickChain()
	log.Debug("fossil tick chain", "entries", len(f.ticks), "fn", fmt.Sprintf("%04X:%04X", ent[0], ent[1]))
	c.R[cpu.AX] = 0
}

func (m *Machine) tickChainHooked() bool {
	c := m.CPU
	return c.Read16(0, 0x1C*4) == fossilTickOff && c.Read16(0, 0x1C*4+2) == stubSeg
}

// writeTickChain generates CALL FAR entry... ; JMP FAR old1C.
func (m *Machine) writeTickChain() {
	var code []byte
	far := func(op byte, seg, off uint16) {
		code = append(code, op, byte(off), byte(off>>8), byte(seg), byte(seg>>8))
	}
	for _, e := range m.com.ticks {
		far(0x9A, e[0], e[1])
	}
	far(0xEA, m.com.old1C[0], m.com.old1C[1])
	m.writeBytes(stubSeg, fossilTickOff, code)
}
