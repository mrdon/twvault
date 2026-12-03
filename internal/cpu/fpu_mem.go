package cpu

import "github.com/mrdon/twvault/internal/x87"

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

// eaBytes reads n bytes of the memory operand.
func (c *CPU) eaBytes(n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = c.eaRead8(uint32(i))
	}
	return b
}

func (c *CPU) eaWriteBytes(b []byte) {
	for i, v := range b {
		c.eaWrite8(uint32(i), v)
	}
}

func (c *CPU) loadExt80(k uint32) float64 {
	return x87.Ext80ToFloat(c.eaRead64(k), c.eaRead16(k+8))
}

func (c *CPU) storeExt80(k uint32, v float64) {
	m, se := x87.FloatToExt80(v)
	c.eaWrite64(k, m)
	c.eaWrite16(k+8, se)
}

// fpuEnv stores the 14-byte (16-bit) or 28-byte (32-bit operand size)
// real-mode environment and returns its size.
func (c *CPU) fpuStoreEnv(f *FPU) uint32 {
	ip := uint32(f.lastCS)<<4 + uint32(f.lastIP)
	dp := uint32(f.lastDS)<<4 + uint32(f.lastDP)
	vals := []uint32{
		uint32(f.CW), uint32(f.Status()), uint32(f.TagWord()),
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
	f.SetStatus(c.eaRead16(step))
	f.SetTagWord(c.eaRead16(2 * step))
	return step * 7
}

func (c *CPU) fpuSave(f *FPU) {
	n := c.fpuStoreEnv(f)
	for i := 0; i < 8; i++ {
		c.storeExt80(n+uint32(i)*10, f.St[f.Phys(i)])
	}
	f.init()
}

func (c *CPU) fpuRestore(f *FPU) {
	n := c.fpuLoadEnv(f)
	tw := c.eaRead16(n / 7 * 2)
	for i := 0; i < 8; i++ {
		f.SetPhys(f.Phys(i), c.loadExt80(n+uint32(i)*10))
	}
	f.SetTagWord(tw)
}
