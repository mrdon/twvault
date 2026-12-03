package cpu

import (
	"math"

	"github.com/mrdon/twvault/internal/x87"
)

// fpuExec executes an ESC (D8-DF) instruction on the coprocessor.
func (c *CPU) fpuExec(op byte) error {
	f := c.FPU
	c.decodeModRM()
	reg := c.modrmReg
	if c.modrmMod == 3 {
		return c.fpuReg(f, op, reg, int(c.modrmRM))
	}
	if !(op == 0xD9 && reg >= 4) && !(op == 0xDD && reg >= 4) {
		f.lastIP, f.lastCS = c.opIP, c.opCS
		f.lastOp = uint16(op&7)<<8 | uint16(c.modrmMod)<<6 | uint16(reg)<<3 | uint16(c.modrmRM)
		f.lastDP, f.lastDS = uint16(c.eaOff), c.S[c.eaSeg]
	}
	switch op {
	case 0xD8:
		f.memArith(reg, float64(math.Float32frombits(c.eaRead32(0))))
	case 0xDA:
		f.memArith(reg, float64(int32(c.eaRead32(0))))
	case 0xDC:
		f.memArith(reg, math.Float64frombits(c.eaRead64(0)))
	case 0xDE:
		f.memArith(reg, float64(int16(c.eaRead16(0))))
	case 0xD9:
		return c.fpuD9mem(f, reg)
	case 0xDB:
		return c.fpuDBmem(f, reg)
	case 0xDD:
		return c.fpuDDmem(f, reg)
	case 0xDF:
		return c.fpuDFmem(f, reg)
	}
	return nil
}

func (c *CPU) fpuD9mem(f *FPU, reg byte) error {
	switch reg {
	case 0:
		f.Push(float64(math.Float32frombits(c.eaRead32(0))))
	case 2, 3:
		c.eaWrite32(0, math.Float32bits(float32(f.Get(0))))
		if reg == 3 {
			f.Pop()
		}
	case 4:
		c.fpuLoadEnv(f)
	case 5:
		f.CW = c.eaRead16(0)
	case 6:
		c.fpuStoreEnv(f)
	case 7:
		c.eaWrite16(0, f.CW)
	default:
		return c.fault("invalid FPU opcode D9 /%d", reg)
	}
	return nil
}

func (c *CPU) fpuDBmem(f *FPU, reg byte) error {
	switch reg {
	case 0:
		f.Push(float64(int32(c.eaRead32(0))))
	case 2, 3:
		c.eaWrite32(0, uint32(f.ToInt(f.Get(0), 32)))
		if reg == 3 {
			f.Pop()
		}
	case 5:
		f.LoadExt80(c.eaBytes(10))
	case 7:
		b := f.Ext80()
		c.eaWriteBytes(b[:])
		f.Pop()
	default:
		return c.fault("invalid FPU opcode DB /%d", reg)
	}
	return nil
}

func (c *CPU) fpuDDmem(f *FPU, reg byte) error {
	switch reg {
	case 0:
		f.Push(math.Float64frombits(c.eaRead64(0)))
	case 2, 3:
		c.eaWrite64(0, math.Float64bits(f.Get(0)))
		if reg == 3 {
			f.Pop()
		}
	case 4:
		c.fpuRestore(f)
	case 6:
		c.fpuSave(f)
	case 7:
		c.eaWrite16(0, f.Status())
	default:
		return c.fault("invalid FPU opcode DD /%d", reg)
	}
	return nil
}

func (c *CPU) fpuDFmem(f *FPU, reg byte) error {
	switch reg {
	case 0:
		f.Push(float64(int16(c.eaRead16(0))))
	case 2, 3:
		c.eaWrite16(0, uint16(f.ToInt(f.Get(0), 16)))
		if reg == 3 {
			f.Pop()
		}
	case 4:
		f.LoadBCD(c.eaBytes(10))
	case 5:
		f.LoadInt64(int64(c.eaRead64(0)))
	case 6:
		b := f.BCD()
		c.eaWriteBytes(b[:])
		f.Pop()
	case 7:
		c.eaWrite64(0, uint64(f.Int64()))
		f.Pop()
	default:
		return c.fault("invalid FPU opcode DF /%d", reg)
	}
	return nil
}

// fpuReg executes the register forms (mod == 3).
func (c *CPU) fpuReg(f *FPU, op, reg byte, i int) error {
	switch op {
	case 0xD8:
		f.memArith(reg, f.Get(i))
	case 0xDC, 0xDE:
		pop := op == 0xDE
		switch reg {
		case 2, 3: // FCOM/FCOMP aliases; DE D9 is FCOMPP
			f.Compare(f.Get(0), f.Get(i))
			if pop || reg == 3 {
				f.Pop()
			}
			if op == 0xDE && reg == 3 {
				f.Pop()
			}
			return nil
		}
		// dst is ST(i); FSUB/FSUBR and FDIV/FDIVR encodings are swapped.
		r := reg
		if r >= 4 {
			r ^= 1
		}
		f.Set(i, f.Arith(r, f.Get(i), f.Get(0)))
		if pop {
			f.Pop()
		}
	case 0xD9:
		return c.fpuD9reg(f, reg, i)
	case 0xDA:
		if reg == 5 && i == 1 { // FUCOMPP
			f.Compare(f.Get(0), f.Get(1))
			f.Pop()
			f.Pop()
			return nil
		}
		return c.fault("invalid FPU opcode DA %02X", 0xC0|reg<<3|byte(i))
	case 0xDB:
		switch reg<<3 | byte(i) {
		case 0x20, 0x21, 0x24: // FENI, FDISI, FSETPM: no-ops on a 387
		case 0x22:
			f.SW &^= 0x80FF
		case 0x23:
			f.init()
		default:
			return c.fault("invalid FPU opcode DB %02X", 0xC0|reg<<3|byte(i))
		}
	case 0xDD:
		switch reg {
		case 0:
			f.Free(i)
		case 1:
			f.Exchange(i)
		case 2, 3:
			f.StoreST(i)
			if reg == 3 {
				f.Pop()
			}
		case 4, 5:
			f.Compare(f.Get(0), f.Get(i))
			if reg == 5 {
				f.Pop()
			}
		default:
			return c.fault("invalid FPU opcode DD %02X", 0xC0|reg<<3|byte(i))
		}
	case 0xDF:
		switch reg {
		case 0: // FFREEP
			f.Free(i)
			f.Pop()
		case 1:
			f.Exchange(i)
		case 2, 3:
			f.StoreST(i)
			f.Pop()
		case 4:
			if i != 0 {
				return c.fault("invalid FPU opcode DF %02X", 0xE0|byte(i))
			}
			c.R[AX] = f.Status()
		default:
			return c.fault("invalid FPU opcode DF %02X", 0xC0|reg<<3|byte(i))
		}
	}
	return nil
}

func (c *CPU) fpuD9reg(f *FPU, reg byte, i int) error {
	switch reg {
	case 0:
		f.PushST(i)
		return nil
	case 1:
		f.Exchange(i)
		return nil
	case 2: // FNOP
		return nil
	case 3: // FSTP1 alias
		f.StoreST(i)
		f.Pop()
		return nil
	case 5:
		if i == 7 {
			break
		}
		f.Push(x87.Constants[i])
		return nil
	case 4:
		return c.fpuD9E0(f, i)
	case 6, 7:
		f.Transcend((reg-6)*8 + byte(i))
		return nil
	}
	return c.fault("invalid FPU opcode D9 %02X", 0xC0|reg<<3|byte(i))
}

func (c *CPU) fpuD9E0(f *FPU, i int) error {
	switch i {
	case 0:
		f.Set(0, -f.Get(0))
	case 1:
		f.Set(0, math.Abs(f.Get(0)))
	case 4:
		f.Compare(f.Get(0), 0)
	case 5:
		f.Examine()
	default:
		return c.fault("invalid FPU opcode D9 %02X", 0xE0|byte(i))
	}
	return nil
}
