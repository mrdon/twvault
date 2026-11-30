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

func (c *CPU) setSZP(res uint32, sz int) {
	mask, sign := widthMask(sz)
	res &= mask
	c.setFlag(FlagZF, res == 0)
	c.setFlag(FlagSF, res&sign != 0)
	c.setFlag(FlagPF, bits.OnesCount8(uint8(res))%2 == 0)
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
// caller must not store the result.
func (c *CPU) alu(op int, a, b uint32, sz int) uint32 {
	mask, sign := widthMask(sz)
	a &= mask
	b &= mask
	var res uint32
	switch op {
	case opADD, opADC:
		carry := uint32(0)
		if op == opADC && c.flag(FlagCF) {
			carry = 1
		}
		res = a + b + carry
		c.setFlag(FlagCF, uint64(a)+uint64(b)+uint64(carry) > uint64(mask))
		c.setFlag(FlagAF, (a^b^res)&0x10 != 0)
		c.setFlag(FlagOF, (^(a^b))&(a^res)&sign != 0)
	case opSUB, opSBB, opCMP:
		borrow := uint32(0)
		if op == opSBB && c.flag(FlagCF) {
			borrow = 1
		}
		res = a - b - borrow
		c.setFlag(FlagCF, uint64(a) < uint64(b)+uint64(borrow))
		c.setFlag(FlagAF, (a^b^res)&0x10 != 0)
		c.setFlag(FlagOF, (a^b)&(a^res)&sign != 0)
	case opOR, opAND, opXOR:
		switch op {
		case opOR:
			res = a | b
		case opAND:
			res = a & b
		default:
			res = a ^ b
		}
		c.setFlag(FlagCF, false)
		c.setFlag(FlagOF, false)
		c.setFlag(FlagAF, false)
	}
	res &= mask
	c.setSZP(res, sz)
	return res
}

func (c *CPU) inc(v uint32, sz int) uint32 {
	cf := c.flag(FlagCF)
	r := c.alu(opADD, v, 1, sz)
	c.setFlag(FlagCF, cf)
	return r
}

func (c *CPU) dec(v uint32, sz int) uint32 {
	cf := c.flag(FlagCF)
	r := c.alu(opSUB, v, 1, sz)
	c.setFlag(FlagCF, cf)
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
