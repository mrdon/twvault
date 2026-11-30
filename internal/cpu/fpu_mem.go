package cpu

import "math"

// memory operand helpers for the FPU, relative to the decoded ModRM address

func (c *CPU) eaRead8(k uint32) byte { return c.Mem[c.eaLin(k)] }

func (c *CPU) eaWrite8(k uint32, v byte) { c.Mem[c.eaLin(k)] = v }

func (c *CPU) eaRead16(k uint32) uint16 {
	return uint16(c.eaRead8(k)) | uint16(c.eaRead8(k+1))<<8
}

func (c *CPU) eaWrite16(k uint32, v uint16) {
	c.eaWrite8(k, byte(v))
	c.eaWrite8(k+1, byte(v>>8))
}

func (c *CPU) eaRead32(k uint32) uint32 {
	return uint32(c.eaRead16(k)) | uint32(c.eaRead16(k+2))<<16
}

func (c *CPU) eaWrite32(k uint32, v uint32) {
	c.eaWrite16(k, uint16(v))
	c.eaWrite16(k+2, uint16(v>>16))
}

func (c *CPU) eaRead64(k uint32) uint64 {
	return uint64(c.eaRead32(k)) | uint64(c.eaRead32(k+4))<<32
}

func (c *CPU) eaWrite64(k uint32, v uint64) {
	c.eaWrite32(k, uint32(v))
	c.eaWrite32(k+4, uint32(v>>32))
}

// ext80ToFloat converts an 80-bit extended real to float64 (rounding to
// nearest).
func ext80ToFloat(mant uint64, se uint16) float64 {
	neg := se&0x8000 != 0
	exp := int(se & 0x7FFF)
	var v float64
	switch {
	case exp == 0x7FFF:
		if mant<<1 == 0 {
			v = math.Inf(1)
		} else {
			v = math.NaN()
		}
	case mant == 0:
		v = 0
	default:
		if exp == 0 {
			exp = 1 // denormal
		}
		v = math.Ldexp(float64(mant), exp-16383-63)
	}
	if neg {
		v = math.Copysign(v, -1)
	}
	return v
}

// floatToExt80 converts a float64 to an 80-bit extended real (exactly).
func floatToExt80(v float64) (mant uint64, se uint16) {
	if math.Signbit(v) {
		se = 0x8000
	}
	switch {
	case math.IsNaN(v):
		return 0xC000000000000000, se | 0x7FFF
	case math.IsInf(v, 0):
		return 0x8000000000000000, se | 0x7FFF
	case v == 0:
		return 0, se
	}
	fr, exp := math.Frexp(math.Abs(v)) // v = fr * 2^exp, 0.5 <= fr < 1
	mant = uint64(math.Ldexp(fr, 64))
	return mant, se | uint16(exp-1+16383)
}

func (c *CPU) loadExt80(k uint32) float64 {
	return ext80ToFloat(c.eaRead64(k), c.eaRead16(k+8))
}

func (c *CPU) storeExt80(k uint32, v float64) {
	m, se := floatToExt80(v)
	c.eaWrite64(k, m)
	c.eaWrite16(k+8, se)
}

// loadBCD reads an 18-digit packed BCD integer (FBLD).
func (c *CPU) loadBCD() float64 {
	var v float64
	for i := 8; i >= 0; i-- {
		b := c.eaRead8(uint32(i))
		v = v*100 + float64(b>>4)*10 + float64(b&0xF)
	}
	if c.eaRead8(9)&0x80 != 0 {
		v = -v
	}
	return v
}

// storeBCD writes an 18-digit packed BCD integer (FBSTP).
func (c *CPU) storeBCD(f *FPU, v float64) {
	r := f.round(v)
	if math.IsNaN(r) || math.Abs(r) >= 1e18 {
		f.SW |= fswIE
		for i := uint32(0); i < 7; i++ {
			c.eaWrite8(i, 0)
		}
		c.eaWrite8(7, 0xC0)
		c.eaWrite8(8, 0xFF)
		c.eaWrite8(9, 0xFF)
		return
	}
	n := uint64(math.Abs(r))
	for i := uint32(0); i < 9; i++ {
		d := n % 100
		n /= 100
		c.eaWrite8(i, byte(d/10)<<4|byte(d%10))
	}
	var sign byte
	if math.Signbit(r) {
		sign = 0x80
	}
	c.eaWrite8(9, sign)
}

// fpuEnv stores the 14-byte (16-bit) or 28-byte (32-bit operand size)
// real-mode environment and returns its size.
func (c *CPU) fpuStoreEnv(f *FPU) uint32 {
	ip := uint32(f.lastCS)<<4 + uint32(f.lastIP)
	dp := uint32(f.lastDS)<<4 + uint32(f.lastDP)
	vals := []uint32{
		uint32(f.CW), uint32(f.status()), uint32(f.tagWord()),
		ip & 0xFFFF, (ip>>16)<<12 | uint32(f.lastOp&0x7FF),
		dp & 0xFFFF, (dp >> 16) << 12,
	}
	step := uint32(2)
	if c.opsz32 {
		step = 4
	}
	for i, v := range vals {
		if step == 4 {
			c.eaWrite32(uint32(i)*4, v)
		} else {
			c.eaWrite16(uint32(i)*2, uint16(v))
		}
	}
	return step * 7
}

func (c *CPU) fpuLoadEnv(f *FPU) uint32 {
	step := uint32(2)
	if c.opsz32 {
		step = 4
	}
	f.CW = c.eaRead16(0)
	f.setStatus(c.eaRead16(step))
	f.setTagWord(c.eaRead16(2 * step))
	return step * 7
}

func (c *CPU) fpuSave(f *FPU) {
	n := c.fpuStoreEnv(f)
	for i := 0; i < 8; i++ {
		c.storeExt80(n+uint32(i)*10, f.st[f.phys(i)])
	}
	f.init()
}

func (c *CPU) fpuRestore(f *FPU) {
	n := c.fpuLoadEnv(f)
	tw := c.eaRead16(n / 7 * 2)
	for i := 0; i < 8; i++ {
		f.st[f.phys(i)] = c.loadExt80(n + uint32(i)*10)
	}
	f.setTagWord(tw)
}
