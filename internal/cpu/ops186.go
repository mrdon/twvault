package cpu

// exec186 is PUSHA, POPA, BOUND, PUSH imm and IMUL imm.
func (c *CPU) exec186(op byte) {
	switch op {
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
	}
}

// exec8C is MOV r/m,Sreg, LEA, MOV Sreg,r/m and POP r/m.
func (c *CPU) exec8C(op byte) error {
	switch op {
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
		// A register operand leaves the effective address as the last
		// memory operand had it, as before.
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
	}
	return nil
}

// exec98 is CBW, CWD, CALL far, WAIT, PUSHF, POPF, SAHF and LAHF.
func (c *CPU) exec98(op byte) {
	switch op {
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
	case 0x9A: // CALL far
		if c.opsz32 {
			off := c.fetch32()
			seg := c.fetch16()
			c.pushv(4, uint32(c.S[CS]))
			c.pushv(4, uint32(c.IP))
			c.S[CS], c.IP = seg, uint16(off)
			return
		}
		off := c.fetch16()
		seg := c.fetch16()
		c.Push(c.S[CS])
		c.Push(c.IP)
		c.S[CS], c.IP = seg, off
	case 0x9B: // WAIT
	case 0x9C:
		c.pushv(c.stackSize(), uint32(c.pushedFlags()))
	case 0x9D:
		c.setFlagsWord(uint16(c.popv(c.stackSize())))
	case 0x9E:
		c.Flags = c.Flags&0xFF00 | uint16(c.AH())&0xD5 | 0x02
	case 0x9F:
		c.SetAH(byte(c.Flags))
	}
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
