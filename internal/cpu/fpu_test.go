package cpu

import (
	"math"
	"testing"

	"github.com/mrdon/twvault/internal/x87"
)

// Operands live at DS:0000 (DS=2000h).
func TestFPUInstructions(t *testing.T) {
	tests := []struct {
		name  string
		code  []byte
		setup func(c *CPU)
		check func(c *CPU) bool
	}{
		{"Turbo Pascal 387 detection", []byte{
			0xDB, 0xE3, // fninit
			0xD9, 0x3E, 0x00, 0x00, // fnstcw [0]
			0xDB, 0xE1, // fdisi (no-op on a 387)
			0xD9, 0x3E, 0x02, 0x00, // fnstcw [2]
			0xD9, 0xE8, 0xD9, 0xEE, 0xDE, 0xF9, // fld1; fldz; fdivp -> +inf
			0xD9, 0xC0, 0xD9, 0xE0, // fld st0; fchs -> -inf
			0xDE, 0xD9, // fcompp
			0xDF, 0xE0, 0x9E, // fstsw ax; sahf
		}, nil, func(c *CPU) bool {
			// 387: affine infinity, so +inf != -inf (ZF clear); FDISI ignored
			return c.Read16(0x2000, 0) == 0x037F && c.Read16(0x2000, 2) == 0x037F && !c.flag(FlagZF) && c.FPU.Empty(0)
		}},
		{"fild/fmul/fistp", []byte{
			0xDF, 0x06, 0x00, 0x00, // fild word [0]
			0xDA, 0x0E, 0x02, 0x00, // fimul dword [2]
			0xDB, 0x1E, 0x08, 0x00, // fistp dword [8]
		}, func(c *CPU) {
			c.Write16(0x2000, 0, uint16(0xFFFD)) // -3
			c.Write16(0x2000, 2, 1000)
		}, func(c *CPU) bool { return int32(c.Read16(0x2000, 8))|int32(c.Read16(0x2000, 10))<<16 == -3000 }},
		{"fistp rounds per control word", []byte{
			0xD9, 0x2E, 0x10, 0x00, // fldcw [10] (truncate)
			0xDD, 0x06, 0x00, 0x00, // fld qword [0]
			0xDF, 0x1E, 0x08, 0x00, // fistp word [8]
			0xD9, 0x2E, 0x12, 0x00, // fldcw [12] (nearest)
			0xDD, 0x06, 0x00, 0x00, // fld qword [0]
			0xDF, 0x1E, 0x0A, 0x00, // fistp word [A]
		}, func(c *CPU) {
			put64(c, 0, math.Float64bits(2.75))
			c.Write16(0x2000, 0x10, 0x0F7F)
			c.Write16(0x2000, 0x12, 0x037F)
		}, func(c *CPU) bool { return c.Read16(0x2000, 8) == 2 && c.Read16(0x2000, 0xA) == 3 }},
		{"80-bit load/store round trip", []byte{
			0xDB, 0x2E, 0x00, 0x00, // fld tbyte [0]
			0xDB, 0x3E, 0x10, 0x00, // fstp tbyte [10]
		}, func(c *CPU) {
			// pi as an 80-bit extended: 4000 C90FDAA22168C000 (rounded to double)
			put64(c, 0, 0xC90FDAA22168C000)
			c.Write16(0x2000, 8, 0x4000)
		}, func(c *CPU) bool {
			return get64(c, 0x10) == 0xC90FDAA22168C000 && c.Read16(0x2000, 0x18) == 0x4000
		}},
		{"fcom sets C0 for less-than", []byte{
			0xD9, 0xE8, // fld1
			0xD8, 0x1E, 0x00, 0x00, // fcomp dword [0] (2.0)
			0xDF, 0xE0, 0x9E, // fstsw ax; sahf
		}, func(c *CPU) {
			b := math.Float32bits(2)
			c.Write16(0x2000, 0, uint16(b))
			c.Write16(0x2000, 2, uint16(b>>16))
		}, func(c *CPU) bool { return c.flag(FlagCF) && !c.flag(FlagZF) }},
		{"fsubrp/fdivp operand order", []byte{
			0xDD, 0x06, 0x00, 0x00, // fld qword [0]   (10)
			0xDD, 0x06, 0x08, 0x00, // fld qword [8]   (4)
			0xDE, 0xE9, // fsubp st1,st0: 10-4
			0xDD, 0x06, 0x08, 0x00, // fld 4
			0xDE, 0xF9, // fdivp st1,st0: 6/4
			0xDD, 0x1E, 0x10, 0x00, // fstp qword [10]
		}, func(c *CPU) {
			put64(c, 0, math.Float64bits(10))
			put64(c, 8, math.Float64bits(4))
		}, func(c *CPU) bool { return math.Float64frombits(get64(c, 0x10)) == 1.5 }},
		{"fbstp packs BCD", []byte{
			0xDF, 0x06, 0x00, 0x00, // fild word [0]
			0xDF, 0x36, 0x10, 0x00, // fbstp [10]
		}, func(c *CPU) { c.Write16(0x2000, 0, 1234) },
			func(c *CPU) bool { return c.Read16(0x2000, 0x10) == 0x1234 && c.Read8(0x2000, 0x19) == 0 }},
		{"fprem", []byte{
			0xDD, 0x06, 0x08, 0x00, // fld 3
			0xDD, 0x06, 0x00, 0x00, // fld 10
			0xD9, 0xF8, // fprem -> 1
			0xDD, 0x1E, 0x10, 0x00,
		}, func(c *CPU) {
			put64(c, 0, math.Float64bits(10))
			put64(c, 8, math.Float64bits(3))
		}, func(c *CPU) bool { return math.Float64frombits(get64(c, 0x10)) == 1 }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if c := run386(t, tc.code, tc.setup); !tc.check(c) {
				t.Errorf("AX=%04X flags=%04X sw=%04X st0=%v", c.R[AX], c.Flags, c.FPU.Status(), c.FPU.St[c.FPU.Phys(0)])
			}
		})
	}
}

func TestExt80Conversion(t *testing.T) {
	for _, v := range []float64{0, 1, -1, 0.1, 1e300, -2.5e-310, math.Inf(1), math.Pi} {
		m, se := x87.FloatToExt80(v)
		if got := x87.Ext80ToFloat(m, se); got != v {
			t.Errorf("%v round-tripped to %v", v, got)
		}
	}
	if !math.IsNaN(x87.Ext80ToFloat(x87.FloatToExt80(math.NaN()))) {
		t.Error("NaN lost")
	}
}

func put64(c *CPU, off uint16, v uint64) {
	for i := uint16(0); i < 8; i++ {
		c.Write8(0x2000, off+i, byte(v>>(8*i)))
	}
}

func get64(c *CPU, off uint16) uint64 {
	var v uint64
	for i := uint16(0); i < 8; i++ {
		v |= uint64(c.Read8(0x2000, off+i)) << (8 * i)
	}
	return v
}
