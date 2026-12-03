package cpu

import "github.com/mrdon/twvault/internal/alu"

// The arithmetic itself is internal/alu's (shared with the Win32
// interpreter); these apply it to the CPU's flags.

// widthMask returns the value mask and sign bit for an operand of sz bytes.
func widthMask(sz int) (mask, sign uint32) { return alu.Width(sz) }

func (c *CPU) setSZP(res uint32, sz int) {
	c.Flags = c.Flags&^(FlagZF|FlagSF|FlagPF) | alu.SZP(res, sz)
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
	var res uint32
	f := c.Flags
	switch op {
	case opADD:
		res, f = alu.Add(a, b, false, sz, f)
	case opADC:
		res, f = alu.Add(a, b, f&FlagCF != 0, sz, f)
	case opSUB, opCMP:
		res, f = alu.Sub(a, b, false, sz, f)
	case opSBB:
		res, f = alu.Sub(a, b, f&FlagCF != 0, sz, f)
	case opOR:
		res, f = alu.Logic(a|b, sz, f)
	case opAND:
		res, f = alu.Logic(a&b, sz, f)
	case opXOR:
		res, f = alu.Logic(a^b, sz, f)
	}
	c.Flags = f
	return res
}

func (c *CPU) inc(v uint32, sz int) uint32 {
	r, f := alu.Inc(v, sz, c.Flags)
	c.Flags = f
	return r
}

func (c *CPU) dec(v uint32, sz int) uint32 {
	r, f := alu.Dec(v, sz, c.Flags)
	c.Flags = f
	return r
}

// shift performs a group-2 rotate/shift.
func (c *CPU) shift(op byte, v uint32, count uint32, sz int) uint32 {
	r, f := alu.Shift(int(op), v, count, sz, c.Flags)
	c.Flags = f
	return r
}
