package cpu

// decodeModRM reads a ModRM byte (and SIB/displacement) and computes the
// effective address for memory operands. 16-bit addressing is done
// here rather than in a function of its own: this is on the path of
// most instructions.
func (c *CPU) decodeModRM() {
	b := c.fetch8()
	mod, rm := b>>6, b&7
	c.modrmMod, c.modrmReg, c.modrmRM = mod, (b>>3)&7, rm
	if mod == 3 {
		return
	}
	def := DS
	if c.adsz32 {
		def = c.decodeEA32()
	} else {
		var off uint16
		switch rm {
		case 0:
			off = c.R[BX] + c.R[SI]
		case 1:
			off = c.R[BX] + c.R[DI]
		case 2:
			off = c.R[BP] + c.R[SI]
			def = SS
		case 3:
			off = c.R[BP] + c.R[DI]
			def = SS
		case 4:
			off = c.R[SI]
		case 5:
			off = c.R[DI]
		case 6:
			if mod == 0 {
				off = c.fetch16()
			} else {
				off = c.R[BP]
				def = SS
			}
		case 7:
			off = c.R[BX]
		}
		switch mod {
		case 1:
			off += uint16(int8(c.fetch8()))
		case 2:
			off += c.fetch16()
		}
		c.eaOff = uint32(off)
	}
	if c.segOver >= 0 {
		c.eaSeg = c.segOver
	} else {
		c.eaSeg = def
	}
}

// decodeEA32 handles 32-bit addressing (67h prefix), including SIB bytes.
func (c *CPU) decodeEA32() int {
	var off uint32
	def := DS
	switch {
	case c.modrmRM == 4:
		sib := c.fetch8()
		scale, index, base := sib>>6, (sib>>3)&7, sib&7
		if base == 5 && c.modrmMod == 0 {
			off = c.fetch32()
		} else {
			off = c.Reg32(int(base))
			if base == SP || base == BP {
				def = SS
			}
		}
		if index != SP {
			off += c.Reg32(int(index)) << scale
		} else if base != 5 || c.modrmMod != 0 {
			off <<= scale // undocumented: no index scales the base (386 quirk)
		}
	case c.modrmRM == 5 && c.modrmMod == 0:
		off = c.fetch32()
	default:
		off = c.Reg32(int(c.modrmRM))
		if c.modrmRM == BP {
			def = SS
		}
	}
	switch c.modrmMod {
	case 1:
		off += uint32(int8(c.fetch8()))
	case 2:
		off += c.fetch32()
	}
	c.eaOff = off
	return def
}

// eaLin returns the linear address of byte k of the memory operand,
// wrapping within the segment for 16-bit addressing.
func (c *CPU) eaLin(k uint32) uint32 {
	return c.lin(c.S[c.eaSeg], c.eaOff+k)
}

// lin converts seg:off to a linear address, honouring the address size.
func (c *CPU) lin(seg uint16, off uint32) uint32 {
	if !c.adsz32 {
		off &= 0xFFFF
	}
	return (uint32(seg)<<4 + off) & 0xFFFFF
}

// readMem / writeMem access sz bytes at seg:off (little endian).
func (c *CPU) readMem(seg uint16, off uint32, sz int) uint32 {
	var v uint32
	for k := sz - 1; k >= 0; k-- {
		v = v<<8 | uint32(c.Mem[c.lin(seg, off+uint32(k))])
	}
	return v
}

func (c *CPU) writeMem(seg uint16, off uint32, sz int, v uint32) {
	for k := 0; k < sz; k++ {
		c.Mem[c.lin(seg, off+uint32(k))] = byte(v >> (8 * k))
	}
}

func (c *CPU) isRegOperand() bool { return c.modrmMod == 3 }

// opSize returns the operand size in bytes for an instruction whose w bit
// is w: 1, or 2/4 depending on the operand-size prefix.
func (c *CPU) opSize(w bool) int {
	if !w {
		return 1
	}
	if c.opsz32 {
		return 4
	}
	return 2
}

// Reg32 returns the full 32-bit general register i (EAX...EDI).
func (c *CPU) Reg32(i int) uint32 { return uint32(c.R[i]) | uint32(c.RH[i])<<16 }

// SetReg32 sets the full 32-bit general register i.
func (c *CPU) SetReg32(i int, v uint32) {
	c.R[i] = uint16(v)
	c.RH[i] = uint16(v >> 16)
}

// gr reads general register i with operand size sz (8-bit uses the
// AL..BH numbering).
func (c *CPU) gr(i byte, sz int) uint32 {
	switch sz {
	case 1:
		return uint32(c.reg8(i))
	case 2:
		return uint32(c.R[i])
	}
	return c.Reg32(int(i))
}

func (c *CPU) setGR(i byte, sz int, v uint32) {
	switch sz {
	case 1:
		c.setReg8(i, byte(v))
	case 2:
		c.R[i] = uint16(v)
	default:
		c.SetReg32(int(i), v)
	}
}

func (c *CPU) rm8() byte {
	if c.modrmMod == 3 {
		return c.reg8(c.modrmRM)
	}
	return c.Mem[c.eaLin(0)]
}

func (c *CPU) setRM8(v byte) {
	if c.modrmMod == 3 {
		c.setReg8(c.modrmRM, v)
		return
	}
	c.Mem[c.eaLin(0)] = v
}

func (c *CPU) rm16() uint16 {
	if c.modrmMod == 3 {
		return c.R[c.modrmRM]
	}
	return c.eaRead16(0)
}

func (c *CPU) setRM16(v uint16) {
	if c.modrmMod == 3 {
		c.R[c.modrmRM] = v
		return
	}
	c.eaWrite16(0, v)
}

// rm reads an r/m operand of sz bytes.
func (c *CPU) rm(sz int) uint32 {
	if c.modrmMod == 3 {
		return c.gr(c.modrmRM, sz)
	}
	return c.readMem(c.S[c.eaSeg], c.eaOff, sz)
}

func (c *CPU) setRM(sz int, v uint32) {
	if c.modrmMod == 3 {
		c.setGR(c.modrmRM, sz, v)
		return
	}
	c.writeMem(c.S[c.eaSeg], c.eaOff, sz, v)
}

// reg reads the ModRM reg field operand.
func (c *CPU) reg(sz int) uint32 { return c.gr(c.modrmReg, sz) }

func (c *CPU) setReg(sz int, v uint32) { c.setGR(c.modrmReg, sz, v) }

// memFar reads a far pointer (offset of sz bytes, then a segment) at the
// effective address.
func (c *CPU) memFar(sz int) (off uint32, seg uint16) {
	return c.readMem(c.S[c.eaSeg], c.eaOff, sz), uint16(c.readMem(c.S[c.eaSeg], c.eaOff+uint32(sz), 2))
}

// fetchImm fetches an immediate of sz bytes.
func (c *CPU) fetchImm(sz int) uint32 {
	switch sz {
	case 1:
		return uint32(c.fetch8())
	case 2:
		return uint32(c.fetch16())
	}
	return c.fetch32()
}

// signExt sign-extends the low sz bytes of v.
func signExt(v uint32, sz int) int64 {
	switch sz {
	case 1:
		return int64(int8(v))
	case 2:
		return int64(int16(v))
	}
	return int64(int32(v))
}
