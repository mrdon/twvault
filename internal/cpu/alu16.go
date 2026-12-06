package cpu

// Group-1 arithmetic for byte and word operands, the common case, with
// the operand width fixed instead of passed: internal/alu's general
// versions spend as long choosing masks as adding. Results and flags
// must be exactly alu's (Add, Sub, Logic); alu16_test.go checks every
// pair of bytes, and of words with ALU16_ALL set.

const statusFlags = FlagCF | FlagPF | FlagAF | FlagZF | FlagSF | FlagOF

// parity is FlagPF for each byte with an even number of set bits.
var parity = func() (t [256]uint16) {
	for i := range t {
		n := 0
		for b := i; b != 0; b >>= 1 {
			n += b & 1
		}
		if n%2 == 0 {
			t[i] = FlagPF
		}
	}
	return t
}()

// alu16 is alu for 16-bit operands.
func (c *CPU) alu16(op int, a, b uint32) uint32 {
	a, b = a&0xFFFF, b&0xFFFF
	f := c.Flags
	var res, of, cf uint32
	switch op {
	case opADD, opADC:
		if op == opADC {
			cf = uint32(f & FlagCF)
		}
		full := a + b + cf
		res, cf = full&0xFFFF, full>>16
		of = ^(a ^ b) & (a ^ res) & 0x8000
	case opSUB, opCMP, opSBB:
		if op == opSBB {
			cf = uint32(f & FlagCF)
		}
		full := a - b - cf
		res, cf = full&0xFFFF, full>>16&1
		of = (a ^ b) & (a ^ res) & 0x8000
	default:
		switch op {
		case opOR:
			res = a | b
		case opAND:
			res = a & b
		default:
			res = a ^ b
		}
		c.Flags = f&^statusFlags | szp16(res)
		return res
	}
	c.Flags = f&^statusFlags | szp16(res) | uint16(cf) | uint16(a^b^res)&FlagAF | uint16(of>>4)
	return res
}

// alu8 is alu for 8-bit operands.
func (c *CPU) alu8(op int, a, b uint32) uint32 {
	a, b = a&0xFF, b&0xFF
	f := c.Flags
	var res, of, cf uint32
	switch op {
	case opADD, opADC:
		if op == opADC {
			cf = uint32(f & FlagCF)
		}
		full := a + b + cf
		res, cf = full&0xFF, full>>8
		of = ^(a ^ b) & (a ^ res) & 0x80
	case opSUB, opCMP, opSBB:
		if op == opSBB {
			cf = uint32(f & FlagCF)
		}
		full := a - b - cf
		res, cf = full&0xFF, full>>8&1
		of = (a ^ b) & (a ^ res) & 0x80
	default:
		switch op {
		case opOR:
			res = a | b
		case opAND:
			res = a & b
		default:
			res = a ^ b
		}
		c.Flags = f&^statusFlags | szp8(res)
		return res
	}
	c.Flags = f&^statusFlags | szp8(res) | uint16(cf) | uint16(a^b^res)&FlagAF | uint16(of<<4)
	return res
}

// szp16 and szp8 are alu.SZP for a result already masked to its width.
func szp16(res uint32) uint16 {
	f := parity[byte(res)] | uint16(res>>8)&FlagSF
	if res == 0 {
		f |= FlagZF
	}
	return f
}

func szp8(res uint32) uint16 {
	f := parity[byte(res)] | uint16(res)&FlagSF
	if res == 0 {
		f |= FlagZF
	}
	return f
}

// inc16 and dec16 are inc and dec of a word: ADD/SUB 1 keeping CF.
func (c *CPU) inc16(v uint32) uint32 {
	cf := c.Flags & FlagCF
	r := c.alu16(opADD, v, 1)
	c.Flags = c.Flags&^FlagCF | cf
	return r
}

func (c *CPU) dec16(v uint32) uint32 {
	cf := c.Flags & FlagCF
	r := c.alu16(opSUB, v, 1)
	c.Flags = c.Flags&^FlagCF | cf
	return r
}
