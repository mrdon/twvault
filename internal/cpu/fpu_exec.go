package cpu

import "math"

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

func (f *FPU) memArith(reg byte, m float64) {
	st0 := f.get(0)
	switch reg {
	case 2, 3:
		f.compare(st0, m)
		if reg == 3 {
			f.pop()
		}
	default:
		f.set(0, f.arith(reg, st0, m))
	}
}

func (c *CPU) fpuD9mem(f *FPU, reg byte) error {
	switch reg {
	case 0:
		f.push(float64(math.Float32frombits(c.eaRead32(0))))
	case 2, 3:
		c.eaWrite32(0, math.Float32bits(float32(f.get(0))))
		if reg == 3 {
			f.pop()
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
		f.push(float64(int32(c.eaRead32(0))))
	case 2, 3:
		c.eaWrite32(0, uint32(f.toInt(f.get(0), 32)))
		if reg == 3 {
			f.pop()
		}
	case 5:
		f.push(c.loadExt80(0))
	case 7:
		c.storeExt80(0, f.get(0))
		f.pop()
	default:
		return c.fault("invalid FPU opcode DB /%d", reg)
	}
	return nil
}

func (c *CPU) fpuDDmem(f *FPU, reg byte) error {
	switch reg {
	case 0:
		f.push(math.Float64frombits(c.eaRead64(0)))
	case 2, 3:
		c.eaWrite64(0, math.Float64bits(f.get(0)))
		if reg == 3 {
			f.pop()
		}
	case 4:
		c.fpuRestore(f)
	case 6:
		c.fpuSave(f)
	case 7:
		c.eaWrite16(0, f.status())
	default:
		return c.fault("invalid FPU opcode DD /%d", reg)
	}
	return nil
}

func (c *CPU) fpuDFmem(f *FPU, reg byte) error {
	switch reg {
	case 0:
		f.push(float64(int16(c.eaRead16(0))))
	case 2, 3:
		c.eaWrite16(0, uint16(f.toInt(f.get(0), 16)))
		if reg == 3 {
			f.pop()
		}
	case 4:
		f.push(c.loadBCD())
	case 5:
		f.push(float64(int64(c.eaRead64(0))))
	case 6:
		c.storeBCD(f, f.get(0))
		f.pop()
	case 7:
		c.eaWrite64(0, uint64(f.toInt(f.get(0), 64)))
		f.pop()
	default:
		return c.fault("invalid FPU opcode DF /%d", reg)
	}
	return nil
}

// fpuReg executes the register forms (mod == 3).
func (c *CPU) fpuReg(f *FPU, op, reg byte, i int) error {
	switch op {
	case 0xD8:
		f.memArith(reg, f.get(i))
	case 0xDC, 0xDE:
		pop := op == 0xDE
		switch reg {
		case 2, 3: // FCOM/FCOMP aliases; DE D9 is FCOMPP
			f.compare(f.get(0), f.get(i))
			if pop || reg == 3 {
				f.pop()
			}
			if op == 0xDE && reg == 3 {
				f.pop()
			}
			return nil
		}
		// dst is ST(i); FSUB/FSUBR and FDIV/FDIVR encodings are swapped.
		r := reg
		if r >= 4 {
			r ^= 1
		}
		f.set(i, f.arith(r, f.get(i), f.get(0)))
		if pop {
			f.pop()
		}
	case 0xD9:
		return c.fpuD9reg(f, reg, i)
	case 0xDA:
		if reg == 5 && i == 1 { // FUCOMPP
			f.compare(f.get(0), f.get(1))
			f.pop()
			f.pop()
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
			f.tag[f.phys(i)] = tagEmpty
		case 1:
			f.exchange(i)
		case 2, 3:
			f.set(i, f.get(0))
			if reg == 3 {
				f.pop()
			}
		case 4, 5:
			f.compare(f.get(0), f.get(i))
			if reg == 5 {
				f.pop()
			}
		default:
			return c.fault("invalid FPU opcode DD %02X", 0xC0|reg<<3|byte(i))
		}
	case 0xDF:
		switch reg {
		case 0: // FFREEP
			f.tag[f.phys(i)] = tagEmpty
			f.pop()
		case 1:
			f.exchange(i)
		case 2, 3:
			f.set(i, f.get(0))
			f.pop()
		case 4:
			if i != 0 {
				return c.fault("invalid FPU opcode DF %02X", 0xE0|byte(i))
			}
			c.R[AX] = f.status()
		default:
			return c.fault("invalid FPU opcode DF %02X", 0xC0|reg<<3|byte(i))
		}
	}
	return nil
}

func (f *FPU) exchange(i int) {
	a, b := f.get(0), f.get(i)
	f.set(0, b)
	f.set(i, a)
}

var fpuConsts = [7]float64{1, math.Log2(10), math.Log2E, math.Pi, math.Log10(2), math.Ln2, 0}

func (c *CPU) fpuD9reg(f *FPU, reg byte, i int) error {
	switch reg {
	case 0:
		f.push(f.get(i))
		return nil
	case 1:
		f.exchange(i)
		return nil
	case 2: // FNOP
		return nil
	case 3: // FSTP1 alias
		f.set(i, f.get(0))
		f.pop()
		return nil
	case 5:
		if i == 7 {
			break
		}
		f.push(fpuConsts[i])
		return nil
	case 4:
		return c.fpuD9E0(f, i)
	case 6, 7:
		return c.fpuTranscend(f, (reg-6)*8+byte(i))
	}
	return c.fault("invalid FPU opcode D9 %02X", 0xC0|reg<<3|byte(i))
}

func (c *CPU) fpuD9E0(f *FPU, i int) error {
	switch i {
	case 0:
		f.set(0, -f.get(0))
	case 1:
		f.set(0, math.Abs(f.get(0)))
	case 4:
		f.compare(f.get(0), 0)
	case 5:
		f.examine()
	default:
		return c.fault("invalid FPU opcode D9 %02X", 0xE0|byte(i))
	}
	return nil
}

// fpuTranscend handles D9 F0-FF (n = low 4 bits).
func (c *CPU) fpuTranscend(f *FPU, n byte) error {
	f.SW &^= fswC1 | fswC2
	switch n {
	case 0: // F2XM1
		f.set(0, math.Exp2(f.get(0))-1)
	case 1: // FYL2X
		f.set(1, f.get(1)*math.Log2(f.get(0)))
		f.pop()
	case 2: // FPTAN
		f.set(0, math.Tan(f.get(0)))
		f.push(1)
	case 3: // FPATAN
		f.set(1, math.Atan2(f.get(1), f.get(0)))
		f.pop()
	case 4: // FXTRACT
		v := f.get(0)
		if v == 0 {
			f.SW |= fswZE
			f.set(0, math.Inf(-1))
			f.push(v)
			break
		}
		fr, exp := math.Frexp(v)
		f.set(0, float64(exp-1))
		f.push(fr * 2)
	case 5, 8: // FPREM1, FPREM
		f.partialRemainder(n == 5)
	case 6: // FDECSTP
		f.top = (f.top - 1) & 7
	case 7: // FINCSTP
		f.top = (f.top + 1) & 7
	case 9: // FYL2XP1
		f.set(1, f.get(1)*math.Log2(1+f.get(0)))
		f.pop()
	case 10:
		v := f.get(0)
		if v < 0 {
			f.SW |= fswIE
		}
		f.set(0, math.Sqrt(v))
	case 11: // FSINCOS
		v := f.get(0)
		f.set(0, math.Sin(v))
		f.push(math.Cos(v))
	case 12:
		f.set(0, f.round(f.get(0)))
	case 13: // FSCALE
		f.set(0, math.Ldexp(f.get(0), int(math.Max(-1e5, math.Min(1e5, math.Trunc(f.get(1)))))))
	case 14:
		f.set(0, math.Sin(f.get(0)))
	case 15:
		f.set(0, math.Cos(f.get(0)))
	}
	return nil
}

// partialRemainder implements FPREM (truncating) and FPREM1 (IEEE). The
// reduction always completes, so C2 is left clear.
func (f *FPU) partialRemainder(ieee bool) {
	a, b := f.get(0), f.get(1)
	if b == 0 || math.IsInf(a, 0) || math.IsNaN(a) || math.IsNaN(b) {
		f.SW |= fswIE
		f.set(0, math.NaN())
		return
	}
	var q, r float64
	if ieee {
		r = math.Remainder(a, b)
		q = math.RoundToEven((a - r) / b)
	} else {
		r = math.Mod(a, b)
		q = math.Trunc(a / b)
	}
	f.set(0, r)
	qi := uint64(math.Abs(q))
	f.SW &^= fswC0 | fswC1 | fswC3
	if qi&1 != 0 {
		f.SW |= fswC1
	}
	if qi&2 != 0 {
		f.SW |= fswC3
	}
	if qi&4 != 0 {
		f.SW |= fswC0
	}
}
