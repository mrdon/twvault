package cpu

func (c *CPU) exec2(op byte) error {
	switch op {
	case 0xA0, 0xA1, 0xA2, 0xA3:
		sz := c.opSize(op&1 != 0)
		var off uint32
		if c.adsz32 {
			off = c.fetch32()
		} else {
			off = uint32(c.fetch16())
		}
		seg := c.dataSeg(DS)
		if op < 0xA2 {
			c.setGR(AX, sz, c.readMem(seg, off, sz))
		} else {
			c.writeMem(seg, off, sz, c.gr(AX, sz))
		}
	case 0xA4, 0xA5, 0xA6, 0xA7, 0xAA, 0xAB, 0xAC, 0xAD, 0xAE, 0xAF:
		c.stringOp(op)
	case 0xA8, 0xA9:
		sz := c.opSize(op&1 != 0)
		c.alu(opAND, c.gr(AX, sz), c.fetchImm(sz), sz)
	case 0xC0, 0xC1, 0xD0, 0xD1, 0xD2, 0xD3:
		c.decodeModRM()
		sz := c.opSize(op&1 != 0)
		var n uint32
		switch op {
		case 0xC0, 0xC1:
			n = uint32(c.fetch8())
		case 0xD0, 0xD1:
			n = 1
		default:
			n = uint32(c.reg8(1))
		}
		c.setRM(sz, c.shift(c.modrmReg, c.rm(sz), n, sz))
	case 0xC2:
		n := c.fetch16()
		c.IP = uint16(c.popv(c.stackSize()))
		c.R[SP] += n
	case 0xC3:
		c.IP = uint16(c.popv(c.stackSize()))
	case 0xC4, 0xC5:
		c.decodeModRM()
		return c.loadFar(op)
	case 0xC6:
		c.decodeModRM()
		c.setRM8(c.fetch8())
	case 0xC7:
		c.decodeModRM()
		sz := c.opSize(true)
		c.setRM(sz, c.fetchImm(sz))
	case 0xC8:
		c.enter()
	case 0xC9: // LEAVE
		sz := c.stackSize()
		c.R[SP] = c.R[BP]
		c.setGR(BP, sz, c.popv(sz))
	case 0xCA, 0xCB:
		var n uint16
		if op == 0xCA {
			n = c.fetch16()
		}
		sz := c.stackSize()
		c.IP = uint16(c.popv(sz))
		c.S[CS] = uint16(c.popv(sz))
		c.R[SP] += n
	case 0xCC:
		c.Interrupt(3)
	case 0xCD:
		c.Interrupt(c.fetch8())
	case 0xCE:
		if c.flag(FlagOF) {
			c.Interrupt(4)
		}
	case 0xCF:
		sz := c.stackSize()
		c.IP = uint16(c.popv(sz))
		c.S[CS] = uint16(c.popv(sz))
		c.setFlagsWord(uint16(c.popv(sz)))
	case 0xD4:
		base := c.fetch8()
		if base == 0 {
			c.divideError()
			return nil
		}
		al := c.AL()
		c.SetAH(al / base)
		c.SetAL(al % base)
		c.setSZP(uint32(c.AL()), 1)
	case 0xD5:
		base := c.fetch8()
		c.SetAL(c.AL() + c.AH()*base)
		c.SetAH(0)
		c.setSZP(uint32(c.AL()), 1)
	case 0xD6: // SALC
		if c.flag(FlagCF) {
			c.SetAL(0xFF)
		} else {
			c.SetAL(0)
		}
	case 0xD7:
		c.SetAL(byte(c.readMem(c.dataSeg(DS), c.idx(BX)+uint32(c.AL()), 1)))
	case 0xE0, 0xE1, 0xE2:
		d := int8(c.fetch8())
		c.setIdx(CX, c.idx(CX)-1)
		take := c.idx(CX) != 0
		if op == 0xE0 {
			take = take && !c.flag(FlagZF)
		} else if op == 0xE1 {
			take = take && c.flag(FlagZF)
		}
		if take {
			c.IP += uint16(d)
		}
	case 0xE3:
		c.jumpRel8(c.idx(CX) == 0)
	case 0xE4, 0xE5:
		c.setGR(AX, c.opSize(op&1 != 0), c.in(uint16(c.fetch8()), c.opSize(op&1 != 0)))
	case 0xE6, 0xE7:
		c.out(uint16(c.fetch8()), c.opSize(op&1 != 0), c.gr(AX, c.opSize(op&1 != 0)))
	case 0xE8:
		sz := c.stackSize()
		d := c.fetchImm(sz)
		c.pushv(sz, uint32(c.IP))
		c.IP += uint16(d)
	case 0xE9:
		c.IP += uint16(c.fetchImm(c.stackSize()))
	case 0xEA:
		off := c.fetchImm(c.stackSize())
		seg := c.fetch16()
		c.S[CS], c.IP = seg, uint16(off)
	case 0xEB:
		c.jumpRel8(true)
	case 0xEC, 0xED:
		c.setGR(AX, c.opSize(op&1 != 0), c.in(c.R[DX], c.opSize(op&1 != 0)))
	case 0xEE, 0xEF:
		c.out(c.R[DX], c.opSize(op&1 != 0), c.gr(AX, c.opSize(op&1 != 0)))
	case TrapOpcode:
		c.Bus.Trap(c, c.fetch8())
	case 0xF4:
		c.Halted = true
	case 0xF5:
		c.Flags ^= FlagCF
	case 0xF6, 0xF7:
		return c.group3(c.opSize(op&1 != 0))
	case 0xF8:
		c.setFlag(FlagCF, false)
	case 0xF9:
		c.setFlag(FlagCF, true)
	case 0xFA:
		c.setFlag(FlagIF, false)
	case 0xFB:
		c.setFlag(FlagIF, true)
	case 0xFC:
		c.setFlag(FlagDF, false)
	case 0xFD:
		c.setFlag(FlagDF, true)
	case 0xFE:
		c.decodeModRM()
		switch c.modrmReg {
		case 0:
			c.setRM8(byte(c.inc(uint32(c.rm8()), 1)))
		case 1:
			c.setRM8(byte(c.dec(uint32(c.rm8()), 1)))
		default:
			return c.fault("invalid FE /%d", c.modrmReg)
		}
	case 0xFF:
		return c.group5()
	default:
		return c.fault("unimplemented opcode %02X", op)
	}
	return nil
}

func (c *CPU) group5() error {
	c.decodeModRM()
	sz := c.opSize(true)
	switch c.modrmReg {
	case 0:
		c.setRM(sz, c.inc(c.rm(sz), sz))
	case 1:
		c.setRM(sz, c.dec(c.rm(sz), sz))
	case 2:
		t := c.rm(sz)
		c.pushv(sz, uint32(c.IP))
		c.IP = uint16(t)
	case 3:
		if c.isRegOperand() {
			return c.fault("far call with register operand")
		}
		off, seg := c.memFar(sz)
		c.pushv(sz, uint32(c.S[CS]))
		c.pushv(sz, uint32(c.IP))
		c.S[CS], c.IP = seg, uint16(off)
	case 4:
		c.IP = uint16(c.rm(sz))
	case 5:
		if c.isRegOperand() {
			return c.fault("far jmp with register operand")
		}
		off, seg := c.memFar(sz)
		c.S[CS], c.IP = seg, uint16(off)
	case 6, 7:
		v := c.rm(sz)
		c.pushv(sz, v)
	}
	return nil
}

// loadFar implements LES/LDS (and, via exec0F, LSS/LFS/LGS).
func (c *CPU) loadFar(op byte) error {
	sz := c.opSize(true)
	off, seg := c.memFar(sz)
	c.setReg(sz, off)
	switch op {
	case 0xC4:
		c.S[ES] = seg
	case 0xC5:
		c.S[DS] = seg
	case 0xB2:
		c.S[SS] = seg
	case 0xB4:
		c.S[FS] = seg
	case 0xB5:
		c.S[GS] = seg
	}
	return nil
}

func (c *CPU) enter() {
	size := c.fetch16()
	level := c.fetch8() & 0x1F
	sz := c.stackSize()
	c.pushv(sz, c.gr(BP, sz))
	frame := c.R[SP]
	for i := byte(1); i < level; i++ {
		c.R[BP] -= uint16(sz)
		c.pushv(sz, c.readMem(c.S[SS], uint32(c.R[BP]), sz))
	}
	if level > 0 {
		c.pushv(sz, uint32(frame))
	}
	if sz == 4 {
		c.SetReg32(BP, uint32(c.RH[SP])<<16|uint32(frame)) // EBP = ESP
	} else {
		c.R[BP] = frame
	}
	c.R[SP] -= size
}

// in/out perform port I/O of sz bytes (dwords as two word accesses).
func (c *CPU) in(port uint16, sz int) uint32 {
	switch sz {
	case 1:
		return uint32(c.Bus.In(port, false))
	case 2:
		return uint32(c.Bus.In(port, true))
	}
	return uint32(c.Bus.In(port, true)) | uint32(c.Bus.In(port+2, true))<<16
}

func (c *CPU) out(port uint16, sz int, v uint32) {
	switch sz {
	case 1:
		c.Bus.Out(port, uint16(v&0xFF), false)
	case 2:
		c.Bus.Out(port, uint16(v), true)
	default:
		c.Bus.Out(port, uint16(v), true)
		c.Bus.Out(port+2, uint16(v>>16), true)
	}
}

// divideError raises INT 0 with IP pointing at the faulting instruction
// (80186+ behaviour).
func (c *CPU) divideError() {
	c.S[CS], c.IP = c.opCS, c.opIP
	c.Interrupt(0)
}

func (c *CPU) group3(sz int) error {
	c.decodeModRM()
	switch c.modrmReg {
	case 0, 1: // TEST
		c.alu(opAND, c.rm(sz), c.fetchImm(sz), sz)
	case 2: // NOT
		c.setRM(sz, ^c.rm(sz))
	case 3: // NEG
		v := c.rm(sz)
		r := c.alu(opSUB, 0, v, sz)
		mask, _ := widthMask(sz)
		c.setFlag(FlagCF, v&mask != 0)
		c.setRM(sz, r)
	case 4, 5:
		c.mul(sz, c.modrmReg == 5)
	case 6, 7:
		c.div(sz, c.modrmReg == 7)
	}
	return nil
}

func (c *CPU) mul(sz int, signed bool) {
	src := c.rm(sz)
	var ov bool
	switch sz {
	case 4:
		if signed {
			r := int64(int32(c.Reg32(AX))) * int64(int32(src))
			c.SetReg32(AX, uint32(r))
			c.SetReg32(DX, uint32(uint64(r)>>32))
			ov = r != int64(int32(r))
		} else {
			r := uint64(c.Reg32(AX)) * uint64(src)
			c.SetReg32(AX, uint32(r))
			c.SetReg32(DX, uint32(r>>32))
			ov = r>>32 != 0
		}
		c.setSZP(c.Reg32(AX), 4)
	case 2:
		if signed {
			r := int32(int16(c.R[AX])) * int32(int16(src))
			c.R[AX], c.R[DX] = uint16(r), uint16(uint32(r)>>16)
			ov = r != int32(int16(r))
		} else {
			r := uint32(c.R[AX]) * src
			c.R[AX], c.R[DX] = uint16(r), uint16(r>>16)
			ov = c.R[DX] != 0
		}
		c.setSZP(uint32(c.R[AX]), 2)
	default:
		if signed {
			r := int16(int8(c.AL())) * int16(int8(src))
			c.R[AX] = uint16(r)
			ov = r != int16(int8(r))
		} else {
			c.R[AX] = uint16(c.AL()) * uint16(src)
			ov = c.AH() != 0
		}
		c.setSZP(uint32(c.AL()), 1)
	}
	c.setFlag(FlagCF, ov)
	c.setFlag(FlagOF, ov)
}

func (c *CPU) div(sz int, signed bool) {
	src := c.rm(sz)
	if src == 0 {
		c.divideError()
		return
	}
	switch sz {
	case 4:
		c.div32(src, signed)
	case 2:
		if signed {
			n := int32(uint32(c.R[DX])<<16 | uint32(c.R[AX]))
			d := int32(int16(src))
			q, r := n/d, n%d
			if q > 32767 || q < -32768 {
				c.divideError()
				return
			}
			c.R[AX], c.R[DX] = uint16(q), uint16(r)
		} else {
			n := uint32(c.R[DX])<<16 | uint32(c.R[AX])
			q, r := n/src, n%src
			if q > 0xFFFF {
				c.divideError()
				return
			}
			c.R[AX], c.R[DX] = uint16(q), uint16(r)
		}
	default:
		if signed {
			n := int16(c.R[AX])
			d := int16(int8(src))
			q, r := n/d, n%d
			if q > 127 || q < -128 {
				c.divideError()
				return
			}
			c.SetAL(byte(q))
			c.SetAH(byte(r))
		} else {
			n := uint32(c.R[AX])
			q, r := n/src, n%src
			if q > 0xFF {
				c.divideError()
				return
			}
			c.SetAL(byte(q))
			c.SetAH(byte(r))
		}
	}
}

func (c *CPU) div32(src uint32, signed bool) {
	n := uint64(c.Reg32(DX))<<32 | uint64(c.Reg32(AX))
	if signed {
		sn, d := int64(n), int64(int32(src))
		if sn == -1<<63 && d == -1 {
			c.divideError()
			return
		}
		q, r := sn/d, sn%d
		if q > 0x7FFFFFFF || q < -0x80000000 {
			c.divideError()
			return
		}
		c.SetReg32(AX, uint32(q))
		c.SetReg32(DX, uint32(r))
		return
	}
	q, r := n/uint64(src), n%uint64(src)
	if q > 0xFFFFFFFF {
		c.divideError()
		return
	}
	c.SetReg32(AX, uint32(q))
	c.SetReg32(DX, uint32(r))
}
