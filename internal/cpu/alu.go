package cpu

import "math/bits"

// widthMask returns the value mask and sign bit for an operand of sz bytes.
func widthMask(sz int) (mask, sign uint32) {
	switch sz {
	case 1:
		return 0xFF, 0x80
	case 2:
		return 0xFFFF, 0x8000
	}
	return 0xFFFFFFFF, 0x80000000
}

// statusFlags are the arithmetic flags an ALU operation defines.
const statusFlags = FlagCF | FlagPF | FlagAF | FlagZF | FlagSF | FlagOF

// flagIf is f when on, else 0.
func flagIf(f uint16, on bool) uint16 {
	if on {
		return f
	}
	return 0
}

// szp returns ZF, SF and PF for a result of sz bytes.
func szp(res uint32, sz int) uint16 {
	mask, sign := widthMask(sz)
	res &= mask
	return flagIf(FlagZF, res == 0) | flagIf(FlagSF, res&sign != 0) |
		flagIf(FlagPF, bits.OnesCount8(uint8(res))%2 == 0)
}

func (c *CPU) setSZP(res uint32, sz int) {
	c.Flags = c.Flags&^(FlagZF|FlagSF|FlagPF) | szp(res, sz)
}

// ALU operation codes in x86 group-1 order.
const (
	opADD = iota
	opOR
	opADC
	opSBB
	opAND
	opSUB
	opXOR
	opCMP
)

// alu performs a group-1 operation and returns the result. For CMP the
// caller must not store the result. The flags are computed together and
// written once: this is the interpreter's hottest path.
func (c *CPU) alu(op int, a, b uint32, sz int) uint32 {
	mask, sign := widthMask(sz)
	a &= mask
	b &= mask
	var res uint32
	var f uint16
	switch op {
	case opADD, opADC:
		carry := uint32(0)
		if op == opADC && c.flag(FlagCF) {
			carry = 1
		}
		res = a + b + carry
		f = flagIf(FlagCF, uint64(a)+uint64(b)+uint64(carry) > uint64(mask)) |
			flagIf(FlagAF, (a^b^res)&0x10 != 0) |
			flagIf(FlagOF, (^(a^b))&(a^res)&sign != 0)
	case opSUB, opSBB, opCMP:
		borrow := uint32(0)
		if op == opSBB && c.flag(FlagCF) {
			borrow = 1
		}
		res = a - b - borrow
		f = flagIf(FlagCF, uint64(a) < uint64(b)+uint64(borrow)) |
			flagIf(FlagAF, (a^b^res)&0x10 != 0) |
			flagIf(FlagOF, (a^b)&(a^res)&sign != 0)
	case opOR:
		res = a | b
	case opAND:
		res = a & b
	case opXOR:
		res = a ^ b
	}
	res &= mask
	c.Flags = c.Flags&^statusFlags | f | szp(res, sz)
	return res
}

// inc and dec are ADD and SUB by 1 that leave CF alone.
func (c *CPU) inc(v uint32, sz int) uint32 {
	cf := c.Flags & FlagCF
	r := c.alu(opADD, v, 1, sz)
	c.Flags = c.Flags&^FlagCF | cf
	return r
}

func (c *CPU) dec(v uint32, sz int) uint32 {
	cf := c.Flags & FlagCF
	r := c.alu(opSUB, v, 1, sz)
	c.Flags = c.Flags&^FlagCF | cf
	return r
}

// shift performs a group-2 rotate/shift.
func (c *CPU) shift(op byte, v uint32, count uint32, sz int) uint32 {
	mask, sign := widthMask(sz)
	nbits := uint32(sz) * 8
	count &= 0x1F // 80186+ behaviour
	v &= mask
	if count == 0 {
		return v
	}
	switch op {
	case 0: // ROL
		for i := uint32(0); i < count; i++ {
			hi := v & sign
			v = (v << 1) & mask
			if hi != 0 {
				v |= 1
			}
		}
		c.setFlag(FlagCF, v&1 != 0)
		c.setFlag(FlagOF, (v&sign != 0) != (v&1 != 0))
	case 1: // ROR
		for i := uint32(0); i < count; i++ {
			lo := v & 1
			v >>= 1
			if lo != 0 {
				v |= sign
			}
		}
		c.setFlag(FlagCF, v&sign != 0)
		c.setFlag(FlagOF, (v&sign != 0) != (v&(sign>>1) != 0))
	case 2: // RCL
		for i := uint32(0); i < count; i++ {
			hi := v & sign
			v = (v << 1) & mask
			if c.flag(FlagCF) {
				v |= 1
			}
			c.setFlag(FlagCF, hi != 0)
		}
		c.setFlag(FlagOF, (v&sign != 0) != c.flag(FlagCF))
	case 3: // RCR
		for i := uint32(0); i < count; i++ {
			lo := v & 1
			c.setFlag(FlagOF, (v&sign != 0) != c.flag(FlagCF))
			v >>= 1
			if c.flag(FlagCF) {
				v |= sign
			}
			c.setFlag(FlagCF, lo != 0)
		}
		c.setFlag(FlagOF, (v&sign != 0) != (v&(sign>>1) != 0))
	case 4, 6: // SHL/SAL
		var cf bool
		if count <= nbits {
			cf = (v>>(nbits-count))&1 != 0
		}
		v = (v << count) & mask
		c.setFlag(FlagCF, cf)
		c.setFlag(FlagOF, (v&sign != 0) != cf)
		c.setSZP(v, sz)
		c.setFlag(FlagAF, false)
	case 5: // SHR
		var cf bool
		if count <= nbits {
			cf = (v>>(count-1))&1 != 0
		}
		// OF reflects the final single-bit step: MSB of the value before it.
		c.setFlag(FlagOF, count <= nbits && (v>>(count-1))&sign != 0)
		if count >= nbits {
			v = 0
		} else {
			v >>= count
		}
		c.setFlag(FlagCF, cf)
		c.setSZP(v, sz)
		c.setFlag(FlagAF, false)
	case 7: // SAR
		sv := int32(signExt(v, sz))
		n := count
		if n > nbits {
			n = nbits
		}
		c.setFlag(FlagCF, (sv>>(n-1))&1 != 0)
		sv >>= n
		v = uint32(sv) & mask
		c.setFlag(FlagOF, false)
		c.setSZP(v, sz)
		c.setFlag(FlagAF, false)
	}
	return v
}
