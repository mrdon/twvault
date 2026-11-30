package cpu

import "math/bits"

// exec0F executes the 386 two-byte (0F-prefixed) opcodes valid in real
// mode.
func (c *CPU) exec0F(op byte) error {
	switch {
	case op >= 0x80 && op <= 0x8F: // Jcc rel16/32
		d := c.fetchImm(c.stackSize())
		if c.cond(op & 0xF) {
			c.IP += uint16(d)
		}
		return nil
	case op >= 0x90 && op <= 0x9F: // SETcc
		c.decodeModRM()
		var v byte
		if c.cond(op & 0xF) {
			v = 1
		}
		c.setRM8(v)
		return nil
	}
	switch op {
	case 0x01:
		return c.group7()
	case 0x06: // CLTS
		c.CR0 &^= 0x8
	case 0x20: // MOV r32, CRn
		c.decodeModRM()
		if c.modrmReg != 0 {
			c.SetReg32(int(c.modrmRM), 0)
			return nil
		}
		c.SetReg32(int(c.modrmRM), c.CR0)
	case 0x22: // MOV CRn, r32
		c.decodeModRM()
		v := c.Reg32(int(c.modrmRM))
		if c.modrmReg == 0 {
			if v&1 != 0 {
				return c.fault("protected mode is not supported (MOV CR0)")
			}
			c.CR0 = v
		}
	case 0xA0, 0xA8:
		c.pushv(c.stackSize(), uint32(c.S[FS+int(op-0xA0)/8]))
	case 0xA1, 0xA9:
		c.S[FS+int(op-0xA1)/8] = uint16(c.popv(c.stackSize()))
	case 0xA3, 0xAB, 0xB3, 0xBB:
		c.decodeModRM()
		c.bitOp((op>>3)&3, c.reg(c.opSize(true)), true)
	case 0xBA:
		c.decodeModRM()
		if c.modrmReg < 4 {
			return c.fault("invalid 0F BA /%d", c.modrmReg)
		}
		c.bitOp(c.modrmReg&3, uint32(c.fetch8()), false)
	case 0xA4, 0xA5, 0xAC, 0xAD:
		c.decodeModRM()
		var n uint32
		if op&1 == 0 {
			n = uint32(c.fetch8())
		} else {
			n = uint32(c.reg8(1))
		}
		c.doubleShift(op >= 0xAC, n)
	case 0xAF:
		c.decodeModRM()
		sz := c.opSize(true)
		c.imulStore(sz, signExt(c.reg(sz), sz)*signExt(c.rm(sz), sz))
	case 0xB2, 0xB4, 0xB5:
		c.decodeModRM()
		return c.loadFar(op)
	case 0xB6, 0xB7, 0xBE, 0xBF: // MOVZX/MOVSX
		c.decodeModRM()
		srcSz := 1
		if op&1 != 0 {
			srcSz = 2
		}
		v := c.rm(srcSz)
		if op >= 0xBE {
			v = uint32(signExt(v, srcSz))
		}
		c.setReg(c.opSize(true), v)
	case 0xBC, 0xBD: // BSF/BSR
		c.decodeModRM()
		sz := c.opSize(true)
		v := c.rm(sz)
		if v == 0 {
			c.setFlag(FlagZF, true)
			return nil
		}
		c.setFlag(FlagZF, false)
		if op == 0xBC {
			c.setReg(sz, uint32(bits.TrailingZeros32(v)))
		} else {
			c.setReg(sz, uint32(31-bits.LeadingZeros32(v)))
		}
	default:
		return c.fault("unimplemented opcode 0F %02X", op)
	}
	return nil
}

// group7 handles 0F 01: only SMSW and LMSW are meaningful in real mode.
func (c *CPU) group7() error {
	c.decodeModRM()
	switch c.modrmReg {
	case 4: // SMSW
		if c.isRegOperand() {
			c.setRM(c.opSize(true), c.CR0)
		} else {
			c.setRM16(uint16(c.CR0))
		}
	case 6: // LMSW
		v := c.rm16()
		if v&1 != 0 {
			return c.fault("protected mode is not supported (LMSW)")
		}
		c.CR0 = c.CR0&^0xE | uint32(v&0xE)
	default:
		return c.fault("unsupported 0F 01 /%d", c.modrmReg)
	}
	return nil
}

// bitOp implements BT/BTS/BTR/BTC (kind 0-3). With a register bit offset
// and a memory operand, the offset is signed and may address outside the
// operand.
func (c *CPU) bitOp(kind byte, off uint32, regOffset bool) {
	sz := c.opSize(true)
	nbits := uint32(sz) * 8
	if regOffset && !c.isRegOperand() {
		so := signExt(off, sz)
		c.eaOff += uint32((so >> bits.TrailingZeros32(nbits)) * int64(sz))
	}
	bit := off & (nbits - 1)
	v := c.rm(sz)
	c.setFlag(FlagCF, v>>bit&1 != 0)
	switch kind {
	case 1:
		v |= 1 << bit
	case 2:
		v &^= 1 << bit
	case 3:
		v ^= 1 << bit
	default:
		return
	}
	c.setRM(sz, v)
}

// doubleShift implements SHLD (right=false) and SHRD. For 16-bit operands
// with counts above 16 the 386 shifts the 48-bit value dst:src:src (SHLD)
// or src:src:dst (SHRD), which TW2002 v3 relies on; this matches the
// SingleStepTests 80386 captures.
func (c *CPU) doubleShift(right bool, n uint32) {
	sz := c.opSize(true)
	nbits := uint32(sz) * 8
	n &= 31
	if n == 0 {
		return
	}
	mask, sign := widthMask(sz)
	dst, src := uint64(c.rm(sz)), uint64(c.reg(sz))
	var res uint64
	var cf bool
	if right {
		wide := src<<nbits | dst
		if sz == 2 {
			wide = src<<32 | wide
		}
		res = wide >> n
		cf = (wide>>(n-1))&1 != 0
	} else {
		wide := dst<<nbits | src
		width := 2 * nbits
		if sz == 2 {
			wide = wide<<16 | src
			width = 48
		}
		res = wide << n >> (width - nbits)
		cf = (wide>>(width-n))&1 != 0
	}
	r := uint32(res) & mask
	c.setFlag(FlagCF, cf)
	c.setFlag(FlagOF, (r^uint32(dst))&sign != 0)
	c.setSZP(r, sz)
	c.setRM(sz, r)
}
