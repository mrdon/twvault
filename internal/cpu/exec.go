package cpu

import "github.com/mrdon/twvault/internal/alu"

// Run executes up to n instructions, as n calls of Step would, and
// returns how many it executed. It returns early, after the instruction,
// when one faults, halts (Halted), or calls the Bus: only the host's
// handlers can change what a host's run loop checks between
// instructions, so the loop need only check when Run returns.
//
// The opcode switch is here rather than in a function of its own, and
// gives every opcode a case so it compiles to a single jump table:
// dispatch is much of an interpreter's cost. The 16-bit forms of the hot
// instructions are done in the switch; 32-bit operands (66h) take the
// general, size-parameterised paths.
func (c *CPU) Run(n int) (int, error) {
	for i := 1; i <= n; i++ {
		trap := c.Flags&FlagTF != 0
		c.opCS, c.opIP = c.S[CS], c.IP
		c.segOver = -1
		c.rep = 0
		c.opsz32, c.adsz32 = false, false
		c.Cycles++
		op := c.fetch8()
		if isPrefix[op] {
			op = c.prefixes(op)
		}
		var err error
		switch op {
		case 0x00, 0x08, 0x10, 0x18, 0x20, 0x28, 0x30, 0x38: // op r/m8, r8
			c.decodeModRM()
			r := c.alu8(int(op>>3), uint32(c.rm8()), uint32(c.reg8(c.modrmReg)))
			if op>>3 != opCMP {
				c.setRM8(byte(r))
			}
		case 0x01, 0x09, 0x11, 0x19, 0x21, 0x29, 0x31, 0x39: // op r/m, r
			c.decodeModRM()
			if c.opsz32 {
				c.execALU(op)
			} else if r := c.alu16(int(op>>3), uint32(c.rm16()), uint32(c.R[c.modrmReg])); op>>3 != opCMP {
				c.setRM16(uint16(r))
			}
		case 0x02, 0x0A, 0x12, 0x1A, 0x22, 0x2A, 0x32, 0x3A: // op r8, r/m8
			c.decodeModRM()
			r := c.alu8(int(op>>3), uint32(c.reg8(c.modrmReg)), uint32(c.rm8()))
			if op>>3 != opCMP {
				c.setReg8(c.modrmReg, byte(r))
			}
		case 0x03, 0x0B, 0x13, 0x1B, 0x23, 0x2B, 0x33, 0x3B: // op r, r/m
			c.decodeModRM()
			if c.opsz32 {
				c.execALU(op)
			} else if r := c.alu16(int(op>>3), uint32(c.R[c.modrmReg]), uint32(c.rm16())); op>>3 != opCMP {
				c.R[c.modrmReg] = uint16(r)
			}
		case 0x04, 0x0C, 0x14, 0x1C, 0x24, 0x2C, 0x34, 0x3C: // op AL, imm8
			r := c.alu8(int(op>>3), uint32(byte(c.R[AX])), uint32(c.fetch8()))
			if op>>3 != opCMP {
				c.R[AX] = c.R[AX]&0xFF00 | uint16(byte(r))
			}
		case 0x05, 0x0D, 0x15, 0x1D, 0x25, 0x2D, 0x35, 0x3D: // op AX, imm
			if c.opsz32 {
				c.execALU(op)
			} else if r := c.alu16(int(op>>3), uint32(c.R[AX]), uint32(c.fetch16())); op>>3 != opCMP {
				c.R[AX] = uint16(r)
			}
		case 0x06, 0x0E, 0x16, 0x1E:
			c.pushv(c.stackSize(), uint32(c.S[op>>3]))
		case 0x07, 0x17, 0x1F:
			c.S[op>>3] = uint16(c.popv(c.stackSize()))
		case 0x0F:
			if c.Model >= Model386 {
				err = c.exec0F(c.fetch8())
			} else {
				err = c.fault("0F-prefixed opcode %02X not supported", c.fetch8())
			}
		case 0x27:
			c.daa()
		case 0x2F:
			c.das()
		case 0x37:
			c.aaa()
		case 0x3F:
			c.aas()
		case 0x40, 0x41, 0x42, 0x43, 0x44, 0x45, 0x46, 0x47:
			if c.opsz32 {
				c.SetReg32(int(op&7), c.inc(c.Reg32(int(op&7)), 4))
			} else {
				c.R[op&7] = uint16(c.inc16(uint32(c.R[op&7])))
			}
		case 0x48, 0x49, 0x4A, 0x4B, 0x4C, 0x4D, 0x4E, 0x4F:
			if c.opsz32 {
				c.SetReg32(int(op&7), c.dec(c.Reg32(int(op&7)), 4))
			} else {
				c.R[op&7] = uint16(c.dec16(uint32(c.R[op&7])))
			}
		case 0x50, 0x51, 0x52, 0x53, 0x55, 0x56, 0x57:
			if c.opsz32 {
				c.pushv(4, c.Reg32(int(op&7)))
			} else {
				c.Push(c.R[op&7])
			}
		case 0x54:
			if c.Model < Model386 {
				// The 8086 and 80186 push SP as decremented; the 286 and
				// later push it as it was. Turbo Pascal's CPU test
				// (Test8086) tells them apart this way, and without it
				// takes a 186 for a 386 and runs 32-bit code.
				c.Push(c.R[SP] - 2)
			} else {
				sz := c.opSize(true)
				c.pushv(sz, c.gr(SP, sz))
			}
		case 0x58, 0x59, 0x5A, 0x5B, 0x5C, 0x5D, 0x5E, 0x5F:
			if c.opsz32 {
				c.SetReg32(int(op&7), c.popv(4))
			} else {
				c.R[op&7] = c.Pop()
			}
		case 0x60, 0x61, 0x62, 0x68, 0x69, 0x6A, 0x6B:
			c.exec186(op)
		case 0x6C, 0x6D, 0x6E, 0x6F:
			c.stringIO(op)
		case 0x70, 0x71, 0x72, 0x73, 0x74, 0x75, 0x76, 0x77,
			0x78, 0x79, 0x7A, 0x7B, 0x7C, 0x7D, 0x7E, 0x7F:
			c.jumpRel8(c.cond(op & 0xF))
		case 0x80, 0x82:
			c.decodeModRM()
			b := c.fetch8()
			r := c.alu8(int(c.modrmReg), uint32(c.rm8()), uint32(b))
			if c.modrmReg != opCMP {
				c.setRM8(byte(r))
			}
		case 0x81, 0x83:
			c.decodeModRM()
			if c.opsz32 {
				c.group1(op)
				break
			}
			var b uint32
			if op == 0x81 {
				b = uint32(c.fetch16())
			} else {
				b = uint32(int8(c.fetch8()))
			}
			r := c.alu16(int(c.modrmReg), uint32(c.rm16()), b)
			if c.modrmReg != opCMP {
				c.setRM16(uint16(r))
			}
		case 0x84:
			c.decodeModRM()
			c.alu8(opAND, uint32(c.rm8()), uint32(c.reg8(c.modrmReg)))
		case 0x85:
			c.decodeModRM()
			if c.opsz32 {
				c.alu(opAND, c.rm(4), c.reg(4), 4)
			} else {
				c.alu16(opAND, uint32(c.rm16()), uint32(c.R[c.modrmReg]))
			}
		case 0x86, 0x87:
			c.decodeModRM()
			sz := c.opSize(op&1 != 0)
			a, b := c.rm(sz), c.reg(sz)
			c.setRM(sz, b)
			c.setReg(sz, a)
		case 0x88:
			c.decodeModRM()
			c.setRM8(c.reg8(c.modrmReg))
		case 0x89:
			c.decodeModRM()
			if c.opsz32 {
				c.setRM(4, c.Reg32(int(c.modrmReg)))
			} else {
				c.setRM16(c.R[c.modrmReg])
			}
		case 0x8A:
			c.decodeModRM()
			c.setReg8(c.modrmReg, c.rm8())
		case 0x8B:
			c.decodeModRM()
			if c.opsz32 {
				c.SetReg32(int(c.modrmReg), c.rm(4))
			} else {
				c.R[c.modrmReg] = c.rm16()
			}
		case 0x8C, 0x8D, 0x8E, 0x8F:
			err = c.exec8C(op)
		case 0x90:
		case 0x91, 0x92, 0x93, 0x94, 0x95, 0x96, 0x97:
			sz := c.opSize(true)
			a, b := c.gr(AX, sz), c.gr(op&7, sz)
			c.setGR(AX, sz, b)
			c.setGR(op&7, sz, a)
		case 0x98, 0x99, 0x9A, 0x9B, 0x9C, 0x9D, 0x9E, 0x9F:
			c.exec98(op)
		case 0xA0, 0xA1, 0xA2, 0xA3:
			c.movMoffs(op)
		case 0xA4, 0xA5, 0xA6, 0xA7, 0xAA, 0xAB, 0xAC, 0xAD, 0xAE, 0xAF:
			c.stringOp(op)
		case 0xA8:
			c.alu8(opAND, uint32(byte(c.R[AX])), uint32(c.fetch8()))
		case 0xA9:
			sz := c.opSize(true)
			c.alu(opAND, c.gr(AX, sz), c.fetchImm(sz), sz)
		case 0xB0, 0xB1, 0xB2, 0xB3, 0xB4, 0xB5, 0xB6, 0xB7:
			c.setReg8(op&7, c.fetch8())
		case 0xB8, 0xB9, 0xBA, 0xBB, 0xBC, 0xBD, 0xBE, 0xBF:
			if c.opsz32 {
				c.SetReg32(int(op&7), c.fetch32())
			} else {
				c.R[op&7] = c.fetch16()
			}
		case 0xC0, 0xC1, 0xD0, 0xD1, 0xD2, 0xD3:
			c.shiftOp(op)
		case 0xC2:
			n := c.fetch16()
			c.IP = uint16(c.popv(c.stackSize()))
			c.R[SP] += n
		case 0xC3:
			c.IP = uint16(c.popv(c.stackSize()))
		case 0xC4, 0xC5:
			c.decodeModRM()
			c.loadFar(op)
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
		case 0xCC, 0xCD, 0xCE, 0xCF, 0xD4, 0xD5, 0xD6, 0xD7:
			c.execCC(op)
		case 0xD8, 0xD9, 0xDA, 0xDB, 0xDC, 0xDD, 0xDE, 0xDF:
			if c.FPU != nil {
				err = c.fpuExec(op)
			} else {
				// FPU escape: decode and ignore operand (no coprocessor).
				c.decodeModRM()
			}
		case 0xE0, 0xE1, 0xE2, 0xE3, 0xE4, 0xE5, 0xE6, 0xE7, 0xEC, 0xED, 0xEE, 0xEF:
			c.execE0(op)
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
		case TrapOpcode:
			c.yield = true
			c.Bus.Trap(c, c.fetch8())
		case 0xF4:
			c.Halted = true
		case 0xF5:
			c.Flags ^= FlagCF
		case 0xF6, 0xF7:
			c.group3(c.opSize(op&1 != 0))
		case 0xF8:
			c.Flags &^= FlagCF
		case 0xF9:
			c.Flags |= FlagCF
		case 0xFA:
			c.Flags &^= FlagIF
		case 0xFB:
			c.Flags |= FlagIF
		case 0xFC:
			c.Flags &^= FlagDF
		case 0xFD:
			c.Flags |= FlagDF
		case 0xFE:
			c.decodeModRM()
			switch c.modrmReg {
			case 0:
				c.setRM8(byte(c.inc(uint32(c.rm8()), 1)))
			case 1:
				c.setRM8(byte(c.dec(uint32(c.rm8()), 1)))
			default:
				err = c.fault("invalid FE /%d", c.modrmReg)
			}
		case 0xFF:
			err = c.group5()
		default:
			// 63, and 64-67 on the 186 (prefixes on the 386); the other
			// prefixes never get here.
			err = c.fault("unimplemented opcode %02X", op)
		}
		if trap && err == nil {
			c.Interrupt(1)
		}
		if err != nil || c.yield || c.Halted {
			c.yield = false
			return i, err
		}
	}
	return max(n, 0), nil
}

// isPrefix marks the bytes prefixes reads: most instructions have none,
// and a table lookup keeps them to one predictable branch.
var isPrefix = [256]bool{0x26: true, 0x2E: true, 0x36: true, 0x3E: true, 0xF0: true, 0xF2: true, 0xF3: true,
	0x64: true, 0x65: true, 0x66: true, 0x67: true}

// prefixes reads the prefixes starting with op and returns the opcode
// after them. 64h-67h are opcodes (undefined ones) before the 386.
func (c *CPU) prefixes(op byte) byte {
	for {
		switch op {
		case 0x26, 0x2E, 0x36, 0x3E:
			c.segOver = int(op>>3) & 3
		case 0xF0: // LOCK
		case 0xF2, 0xF3:
			c.rep = op
		case 0x64, 0x65, 0x66, 0x67:
			if c.Model < Model386 {
				return op
			}
			switch op {
			case 0x66:
				c.opsz32 = true
			case 0x67:
				c.adsz32 = true
			default:
				c.segOver = int(op-0x64) + FS
			}
		default:
			return op
		}
		op = c.fetch8()
	}
}

// cond evaluates a Jcc condition code (low nibble of 0x70-0x7F).
func (c *CPU) cond(cc byte) bool { return alu.Cond(cc, c.Flags) }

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

// execALU is the general form of the group-1 ALU opcodes 00-3D, after
// their ModRM byte, if any.
func (c *CPU) execALU(op byte) {
	aluOp := int(op >> 3)
	sz := c.opSize(op&1 != 0)
	switch op & 7 {
	case 0, 1:
		r := c.alu(aluOp, c.rm(sz), c.reg(sz), sz)
		if aluOp != opCMP {
			c.setRM(sz, r)
		}
	case 2, 3:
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
}

// group1 is 80-83 (ALU r/m, imm) in general form, after the ModRM byte.
func (c *CPU) group1(op byte) {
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
}
