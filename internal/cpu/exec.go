package cpu

// cond evaluates a Jcc condition code (low nibble of 0x70-0x7F).
func (c *CPU) cond(cc byte) bool {
	var r bool
	switch cc >> 1 {
	case 0:
		r = c.flag(FlagOF)
	case 1:
		r = c.flag(FlagCF)
	case 2:
		r = c.flag(FlagZF)
	case 3:
		r = c.flag(FlagCF) || c.flag(FlagZF)
	case 4:
		r = c.flag(FlagSF)
	case 5:
		r = c.flag(FlagPF)
	case 6:
		r = c.flag(FlagSF) != c.flag(FlagOF)
	case 7:
		r = c.flag(FlagZF) || c.flag(FlagSF) != c.flag(FlagOF)
	}
	if cc&1 != 0 {
		return !r
	}
	return r
}

// setFlagsWord loads FLAGS with 8086 fixed bits (12-15 and 1 always set).
// On a 386 in real mode IOPL/NT (bits 12-14) are writable and bit 15 is 0.
func (c *CPU) setFlagsWord(v uint16) {
	if c.Model >= Model386 {
		c.Flags = v&0x7FD5 | 0x0002
		return
	}
	c.Flags = v&0x0FD5 | 0xF002
}

func (c *CPU) jumpRel8(take bool) {
	d := int8(c.fetch8())
	if take {
		c.IP += uint16(d)
	}
}

func (c *CPU) exec(op byte) error {
	// group-1 ALU ops 0x00-0x3D
	if op < 0x40 && op&7 < 6 {
		return c.execALU(op)
	}
	switch {
	case op >= 0x40 && op <= 0x47:
		sz := c.opSize(true)
		c.setGR(op&7, sz, c.inc(c.gr(op&7, sz), sz))
		return nil
	case op >= 0x48 && op <= 0x4F:
		sz := c.opSize(true)
		c.setGR(op&7, sz, c.dec(c.gr(op&7, sz), sz))
		return nil
	case op >= 0x50 && op <= 0x57:
		sz := c.opSize(true)
		if op == 0x54 && c.Model < Model386 {
			// The 8086 and 80186 push SP as decremented; the 286 and
			// later push it as it was. Turbo Pascal's CPU test (Test8086)
			// tells them apart this way, and without it takes a 186
			// for a 386 and runs 32-bit code.
			c.Push(c.R[SP] - 2)
			return nil
		}
		c.pushv(sz, c.gr(op&7, sz))
		return nil
	case op >= 0x58 && op <= 0x5F:
		sz := c.opSize(true)
		c.setGR(op&7, sz, c.popv(sz))
		return nil
	case op >= 0x70 && op <= 0x7F:
		c.jumpRel8(c.cond(op & 0xF))
		return nil
	case op >= 0x91 && op <= 0x97:
		sz := c.opSize(true)
		a, b := c.gr(AX, sz), c.gr(op&7, sz)
		c.setGR(AX, sz, b)
		c.setGR(op&7, sz, a)
		return nil
	case op >= 0xB0 && op <= 0xB7:
		c.setReg8(op&7, c.fetch8())
		return nil
	case op >= 0xB8 && op <= 0xBF:
		sz := c.opSize(true)
		c.setGR(op&7, sz, c.fetchImm(sz))
		return nil
	case op >= 0xD8 && op <= 0xDF:
		if c.FPU != nil {
			return c.fpuExec(op)
		}
		// FPU escape: decode and ignore operand (no coprocessor present).
		c.decodeModRM()
		return nil
	}

	switch op {
	case 0x06, 0x0E, 0x16, 0x1E:
		c.pushv(c.stackSize(), uint32(c.S[op>>3]))
	case 0x07, 0x17, 0x1F:
		c.S[op>>3] = uint16(c.popv(c.stackSize()))
	case 0x0F:
		if c.Model >= Model386 {
			return c.exec0F(c.fetch8())
		}
		return c.fault("0F-prefixed opcode %02X not supported", c.fetch8())
	case 0x27:
		c.daa()
	case 0x2F:
		c.das()
	case 0x37:
		c.aaa()
	case 0x3F:
		c.aas()
	case 0x60: // PUSHA/PUSHAD
		sz := c.opSize(true)
		sp := c.gr(SP, sz)
		for i := byte(0); i < 8; i++ {
			if i == SP {
				c.pushv(sz, sp)
			} else {
				c.pushv(sz, c.gr(i, sz))
			}
		}
	case 0x61: // POPA/POPAD
		sz := c.opSize(true)
		for i := 7; i >= 0; i-- {
			v := c.popv(sz)
			if i != SP {
				c.setGR(byte(i), sz, v)
			} else if sz == 4 {
				c.RH[SP] = uint16(v >> 16) // the 386 loads ESP's high half
			}
		}
	case 0x62: // BOUND
		c.decodeModRM()
		sz := c.opSize(true)
		idx := signExt(c.reg(sz), sz)
		lo := signExt(c.readMem(c.S[c.eaSeg], c.eaOff, sz), sz)
		hi := signExt(c.readMem(c.S[c.eaSeg], c.eaOff+uint32(sz), sz), sz)
		if idx < lo || idx > hi {
			c.IP = c.opIP
			c.Interrupt(5)
		}
	case 0x68:
		sz := c.stackSize()
		c.pushv(sz, c.fetchImm(sz))
	case 0x6A:
		c.pushv(c.stackSize(), uint32(int8(c.fetch8())))
	case 0x69, 0x6B:
		c.decodeModRM()
		sz := c.opSize(true)
		a := signExt(c.rm(sz), sz)
		var b int64
		if op == 0x69 {
			b = signExt(c.fetchImm(sz), sz)
		} else {
			b = int64(int8(c.fetch8()))
		}
		c.imulStore(sz, a*b)
	case 0x6C, 0x6D, 0x6E, 0x6F:
		return c.stringIO(op)
	case 0x80, 0x81, 0x82, 0x83:
		c.decodeModRM()
		sz := c.opSize(op&1 != 0)
		var b uint32
		switch op {
		case 0x81:
			b = c.fetchImm(sz)
		case 0x83:
			b = uint32(int8(c.fetch8()))
		default:
			b = uint32(c.fetch8())
		}
		r := c.alu(int(c.modrmReg), c.rm(sz), b, sz)
		if c.modrmReg != opCMP {
			c.setRM(sz, r)
		}
	case 0x84, 0x85:
		c.decodeModRM()
		sz := c.opSize(op&1 != 0)
		c.alu(opAND, c.rm(sz), c.reg(sz), sz)
	case 0x86, 0x87:
		c.decodeModRM()
		sz := c.opSize(op&1 != 0)
		a, b := c.rm(sz), c.reg(sz)
		c.setRM(sz, b)
		c.setReg(sz, a)
	case 0x88, 0x89:
		c.decodeModRM()
		sz := c.opSize(op&1 != 0)
		c.setRM(sz, c.reg(sz))
	case 0x8A, 0x8B:
		c.decodeModRM()
		sz := c.opSize(op&1 != 0)
		c.setReg(sz, c.rm(sz))
	case 0x8C:
		c.decodeModRM()
		s, err := c.sreg()
		if err != nil {
			return err
		}
		if c.isRegOperand() {
			c.setRM(c.opSize(true), uint32(c.S[s]))
		} else {
			c.setRM16(c.S[s])
		}
	case 0x8D:
		c.decodeModRM()
		c.setReg(c.opSize(true), c.eaOff)
	case 0x8E:
		c.decodeModRM()
		s, err := c.sreg()
		if err != nil {
			return err
		}
		c.S[s] = c.rm16()
	case 0x8F:
		sz := c.opSize(true)
		if c.Model >= Model386 {
			// the 386 computes an ESP-relative address after the pop
			v := c.popv(sz)
			c.decodeModRM()
			c.setRM(sz, v)
			break
		}
		c.decodeModRM()
		v := c.popv(sz)
		c.setRM(sz, v)
	case 0x90:
	case 0x98:
		if c.opsz32 {
			c.SetReg32(AX, uint32(int16(c.R[AX])))
		} else {
			c.R[AX] = uint16(int8(c.R[AX]))
		}
	case 0x99:
		sz := c.opSize(true)
		_, sign := widthMask(sz)
		if c.gr(AX, sz)&sign != 0 {
			c.setGR(DX, sz, 0xFFFFFFFF)
		} else {
			c.setGR(DX, sz, 0)
		}
	case 0x9A:
		sz := c.stackSize()
		off := c.fetchImm(sz)
		seg := c.fetch16()
		c.pushv(sz, uint32(c.S[CS]))
		c.pushv(sz, uint32(c.IP))
		c.S[CS], c.IP = seg, uint16(off)
	case 0x9B: // WAIT
	case 0x9C:
		c.pushv(c.stackSize(), uint32(c.pushedFlags()))
	case 0x9D:
		c.setFlagsWord(uint16(c.popv(c.stackSize())))
	case 0x9E:
		c.Flags = c.Flags&0xFF00 | uint16(c.AH())&0xD5 | 0x02
	case 0x9F:
		c.SetAH(byte(c.Flags))
	default:
		return c.exec2(op)
	}
	return nil
}

// imulStore writes a signed multiply result to the reg operand and sets
// CF/OF when it did not fit.
func (c *CPU) imulStore(sz int, r int64) {
	mask, _ := widthMask(sz)
	c.setReg(sz, uint32(r)&mask)
	ov := r != signExt(uint32(r), sz)
	c.setFlag(FlagCF, ov)
	c.setFlag(FlagOF, ov)
}

// sreg returns the segment register index in the ModRM reg field.
func (c *CPU) sreg() (int, error) {
	if c.Model < Model386 {
		return int(c.modrmReg & 3), nil
	}
	if c.modrmReg > GS {
		return 0, c.fault("invalid segment register %d", c.modrmReg)
	}
	return int(c.modrmReg), nil
}

// pushedFlags is the FLAGS image PUSHF stores.
func (c *CPU) pushedFlags() uint16 {
	if c.Model >= Model386 {
		return c.Flags
	}
	return c.Flags | 0xF002
}

func (c *CPU) execALU(op byte) error {
	aluOp := int(op >> 3)
	sz := c.opSize(op&1 != 0)
	switch op & 7 {
	case 0, 1:
		c.decodeModRM()
		r := c.alu(aluOp, c.rm(sz), c.reg(sz), sz)
		if aluOp != opCMP {
			c.setRM(sz, r)
		}
	case 2, 3:
		c.decodeModRM()
		r := c.alu(aluOp, c.reg(sz), c.rm(sz), sz)
		if aluOp != opCMP {
			c.setReg(sz, r)
		}
	case 4, 5:
		r := c.alu(aluOp, c.gr(AX, sz), c.fetchImm(sz), sz)
		if aluOp != opCMP {
			c.setGR(AX, sz, r)
		}
	}
	return nil
}
