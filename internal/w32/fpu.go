package w32

import (
	"math"

	"golang.org/x/arch/x86/x86asm"
)

// x87 on float64, as internal/cpu's FPU does (80-bit values are rounded to
// double precision). TODO: share internal/cpu's FPU once it has a memory
// interface instead of real-mode addressing.

type fpu struct {
	st    [8]float64
	raw   [8]rawVal // exact bits of a value loaded and not yet changed
	top   int
	depth int
	sw    uint16 // condition codes C0..C3
}

// rawVal keeps the exact bits behind a register: float64 can't hold a 64-bit
// integer or an 80-bit extended exactly, and Delphi code copies memory 8 bytes
// at a time with FILD/FISTP qword, so those must round-trip bit for bit.
type rawVal struct {
	kind byte // 0 none, rawInt64, rawExt80
	b    [10]byte
}

const (
	rawInt64 = 1
	rawExt80 = 2
)

func (f *fpu) get(i int) float64 { return f.st[(f.top+i)&7] }
func (f *fpu) set(i int, v float64) {
	f.st[(f.top+i)&7] = v
	f.raw[(f.top+i)&7] = rawVal{}
}
func (f *fpu) getRaw(i int) rawVal    { return f.raw[(f.top+i)&7] }
func (f *fpu) setRaw(i int, r rawVal) { f.raw[(f.top+i)&7] = r }
func (f *fpu) push(v float64) {
	f.top = (f.top - 1) & 7
	f.st[f.top] = v
	f.raw[f.top] = rawVal{}
	f.depth++
}
func (f *fpu) pop() float64 {
	v := f.st[f.top]
	f.top = (f.top + 1) & 7
	f.depth--
	return v
}

func (f *fpu) status() uint32 { return uint32(f.sw) | uint32(f.top&7)<<11 }

func (f *fpu) compare(a, b float64) {
	f.sw &^= 0x4500
	switch {
	case math.IsNaN(a) || math.IsNaN(b):
		f.sw |= 0x4500
	case a < b:
		f.sw |= 0x0100
	case a == b:
		f.sw |= 0x4000
	}
}

func (c *CPU) round(v float64) float64 {
	switch c.FPUCW >> 10 & 3 {
	case 0:
		return math.RoundToEven(v)
	case 1:
		return math.Floor(v)
	case 2:
		return math.Ceil(v)
	}
	return math.Trunc(v)
}

func stIndex(a x86asm.Arg) (int, bool) {
	if r, ok := a.(x86asm.Reg); ok && r >= x86asm.F0 && r <= x86asm.F7 {
		return int(r - x86asm.F0), true
	}
	return 0, false
}

// memBytes is the x87 memory operand size; x86asm leaves it 0 for some
// forms (80-bit FLD/FSTP, 64-bit FILD/FISTP), so derive it from the opcode.
func memBytes(in *x86asm.Inst) int {
	if in.MemBytes != 0 {
		return in.MemBytes
	}
	op := byte(in.Opcode >> 24)
	reg := byte(in.Opcode>>16) >> 3 & 7
	switch op {
	case 0xD8, 0xD9, 0xDA:
		return 4
	case 0xDB:
		if reg == 5 || reg == 7 {
			return 10
		}
		return 4
	case 0xDC, 0xDD:
		return 8
	case 0xDE:
		return 2
	case 0xDF:
		if reg == 5 || reg == 7 {
			return 8
		}
		return 2
	}
	return 0
}

// fload reads a memory operand as a float (by size and instruction kind).
func (c *CPU) fload(in *x86asm.Inst, a x86asm.Arg, integer bool) float64 {
	if i, ok := stIndex(a); ok {
		return c.FPU.get(i)
	}
	ad := c.ea(a.(x86asm.Mem))
	switch {
	case integer && memBytes(in) == 2:
		return float64(int16(c.R16(ad)))
	case integer && memBytes(in) == 4:
		return float64(int32(c.R32(ad)))
	case integer:
		return float64(int64(uint64(c.R32(ad)) | uint64(c.R32(ad+4))<<32))
	case memBytes(in) == 4:
		return float64(math.Float32frombits(c.R32(ad)))
	case memBytes(in) == 8:
		return math.Float64frombits(uint64(c.R32(ad)) | uint64(c.R32(ad+4))<<32)
	case memBytes(in) == 10:
		mant := uint64(c.R32(ad)) | uint64(c.R32(ad+4))<<32
		return ext80ToFloat(mant, c.R16(ad+8))
	}
	stopf("fload size %d: %v at %#08x", memBytes(in), in, c.LastEIP)
	return 0
}

func (c *CPU) fstore(in *x86asm.Inst, a x86asm.Arg, v float64, integer bool) {
	if i, ok := stIndex(a); ok {
		c.FPU.set(i, v)
		return
	}
	ad := c.ea(a.(x86asm.Mem))
	switch {
	case integer:
		r := c.round(v)
		switch memBytes(in) {
		case 2:
			c.W16(ad, uint16(int16(r)))
		case 4:
			c.W32(ad, uint32(int32(r)))
		default:
			u := uint64(int64(r))
			c.W32(ad, uint32(u))
			c.W32(ad+4, uint32(u>>32))
		}
	case memBytes(in) == 4:
		c.W32(ad, math.Float32bits(float32(v)))
	case memBytes(in) == 8:
		u := math.Float64bits(v)
		c.W32(ad, uint32(u))
		c.W32(ad+4, uint32(u>>32))
	case memBytes(in) == 10:
		mant, se := floatToExt80(v)
		c.W32(ad, uint32(mant))
		c.W32(ad+4, uint32(mant>>32))
		c.W16(ad+8, se)
	default:
		stopf("fstore size %d: %v at %#08x", memBytes(in), in, c.LastEIP)
	}
}

// execFPU runs an x87 instruction; false if op is not an x87 instruction.
func (c *CPU) execFPU(in *x86asm.Inst) bool {
	if c.FPU == nil {
		c.FPU = &fpu{}
	}
	f := c.FPU
	a0, a1 := in.Args[0], in.Args[1]
	// Two-operand register forms are "dst, src"; one-operand memory forms are ST0 op m.
	binary := func(op func(x, y float64) float64, pop bool, integer bool) {
		if a1 != nil {
			d, _ := stIndex(a0)
			f.set(d, op(f.get(d), c.fload(in, a1, false)))
		} else {
			f.set(0, op(f.get(0), c.fload(in, a0, integer)))
		}
		if pop {
			f.pop()
		}
	}
	add := func(x, y float64) float64 { return x + y }
	sub := func(x, y float64) float64 { return x - y }
	subr := func(x, y float64) float64 { return y - x }
	mul := func(x, y float64) float64 { return x * y }
	div := func(x, y float64) float64 { return x / y }
	divr := func(x, y float64) float64 { return y / x }
	switch in.Op {
	case x86asm.FLD:
		r := c.rawLoad(in, a0, false)
		if i, ok := stIndex(a0); ok {
			r = f.getRaw(i)
		}
		f.push(c.fload(in, a0, false))
		f.setRaw(0, r)
	case x86asm.FILD:
		r := c.rawLoad(in, a0, true)
		f.push(c.fload(in, a0, true))
		f.setRaw(0, r)
	case x86asm.FST, x86asm.FSTP:
		if i, ok := stIndex(a0); ok {
			r := f.getRaw(0)
			f.set(i, f.get(0))
			f.setRaw(i, r)
		} else if !c.rawStore(in, a0, f.getRaw(0), false) {
			c.fstore(in, a0, f.get(0), false)
		}
		if in.Op == x86asm.FSTP {
			f.pop()
		}
	case x86asm.FIST, x86asm.FISTP:
		if !c.rawStore(in, a0, f.getRaw(0), true) {
			c.fstore(in, a0, f.get(0), true)
		}
		if in.Op == x86asm.FISTP {
			f.pop()
		}
	case x86asm.FBSTP:
		// 18-digit packed BCD of the rounded value (Delphi's float-to-text).
		var mag uint64
		neg := false
		if r := f.getRaw(0); r.kind == rawInt64 {
			v := int64(uint64(r.b[0]) | uint64(r.b[1])<<8 | uint64(r.b[2])<<16 | uint64(r.b[3])<<24 |
				uint64(r.b[4])<<32 | uint64(r.b[5])<<40 | uint64(r.b[6])<<48 | uint64(r.b[7])<<56)
			neg = v < 0
			if neg {
				v = -v
			}
			mag = uint64(v)
		} else {
			v := c.round(f.get(0))
			neg = math.Signbit(v)
			mag = uint64(math.Abs(v))
		}
		ad := c.ea(a0.(x86asm.Mem))
		for i := uint32(0); i < 9; i++ {
			lo := mag % 10
			mag /= 10
			hi := mag % 10
			mag /= 10
			c.W8(ad+i, byte(hi<<4|lo))
		}
		sign := byte(0)
		if neg {
			sign = 0x80
		}
		c.W8(ad+9, sign)
		f.pop()
	case x86asm.FBLD:
		ad := c.ea(a0.(x86asm.Mem))
		var v float64
		for i := 8; i >= 0; i-- {
			b := c.R8(ad + uint32(i))
			v = v*100 + float64(b>>4)*10 + float64(b&15)
		}
		if c.R8(ad+9)&0x80 != 0 {
			v = -v
		}
		f.push(v)
	case x86asm.FLDZ:
		f.push(0)
	case x86asm.FLD1:
		f.push(1)
	case x86asm.FLDPI:
		f.push(math.Pi)
	case x86asm.FLDL2E:
		f.push(math.Log2E)
	case x86asm.FLDLN2:
		f.push(math.Ln2)
	case x86asm.FLDLG2:
		f.push(math.Log10(2))
	case x86asm.FLDL2T:
		f.push(math.Log2(10))
	case x86asm.FXCH:
		i := 1
		if a0 != nil {
			if j, ok := stIndex(a0); ok && j != 0 {
				i = j
			} else if j, ok := stIndex(a1); ok {
				i = j
			}
		}
		x, rx := f.get(0), f.getRaw(0)
		f.set(0, f.get(i))
		f.setRaw(0, f.getRaw(i))
		f.set(i, x)
		f.setRaw(i, rx)
	case x86asm.FADD, x86asm.FIADD:
		binary(add, false, in.Op == x86asm.FIADD)
	case x86asm.FADDP:
		binary(add, true, false)
	case x86asm.FSUB, x86asm.FISUB:
		binary(sub, false, in.Op == x86asm.FISUB)
	case x86asm.FSUBP:
		binary(sub, true, false)
	case x86asm.FSUBR, x86asm.FISUBR:
		binary(subr, false, in.Op == x86asm.FISUBR)
	case x86asm.FSUBRP:
		binary(subr, true, false)
	case x86asm.FMUL, x86asm.FIMUL:
		binary(mul, false, in.Op == x86asm.FIMUL)
	case x86asm.FMULP:
		binary(mul, true, false)
	case x86asm.FDIV, x86asm.FIDIV:
		binary(div, false, in.Op == x86asm.FIDIV)
	case x86asm.FDIVP:
		binary(div, true, false)
	case x86asm.FDIVR, x86asm.FIDIVR:
		binary(divr, false, in.Op == x86asm.FIDIVR)
	case x86asm.FDIVRP:
		binary(divr, true, false)
	case x86asm.FCOM, x86asm.FCOMP, x86asm.FUCOM, x86asm.FUCOMP, x86asm.FICOM, x86asm.FICOMP:
		var y float64
		switch {
		case a1 != nil:
			y = c.fload(in, a1, false)
		case a0 != nil:
			y = c.fload(in, a0, in.Op == x86asm.FICOM || in.Op == x86asm.FICOMP)
		default:
			y = f.get(1)
		}
		f.compare(f.get(0), y)
		if in.Op == x86asm.FCOMP || in.Op == x86asm.FUCOMP || in.Op == x86asm.FICOMP {
			f.pop()
		}
	case x86asm.FCOMPP, x86asm.FUCOMPP:
		f.compare(f.get(0), f.get(1))
		f.pop()
		f.pop()
	case x86asm.FTST:
		f.compare(f.get(0), 0)
	case x86asm.FCHS:
		f.set(0, -f.get(0))
	case x86asm.FABS:
		f.set(0, math.Abs(f.get(0)))
	case x86asm.FSQRT:
		f.set(0, math.Sqrt(f.get(0)))
	case x86asm.FRNDINT:
		f.set(0, c.round(f.get(0)))
	case x86asm.FSCALE:
		f.set(0, f.get(0)*math.Pow(2, math.Trunc(f.get(1))))
	case x86asm.FPREM, x86asm.FPREM1:
		f.set(0, math.Mod(f.get(0), f.get(1)))
		f.sw &^= 0x0400
	case x86asm.F2XM1:
		f.set(0, math.Pow(2, f.get(0))-1)
	case x86asm.FYL2X:
		v := f.get(1) * math.Log2(f.get(0))
		f.pop()
		f.set(0, v)
	case x86asm.FPATAN:
		v := math.Atan2(f.get(1), f.get(0))
		f.pop()
		f.set(0, v)
	case x86asm.FSIN:
		f.set(0, math.Sin(f.get(0)))
	case x86asm.FCOS:
		f.set(0, math.Cos(f.get(0)))
	case x86asm.FXAM:
		v := f.get(0)
		f.sw &^= 0x4700
		switch {
		case f.depth <= 0:
			f.sw |= 0x4100
		case math.IsNaN(v):
			f.sw |= 0x0100
		case math.IsInf(v, 0):
			f.sw |= 0x0500
		case v == 0:
			f.sw |= 0x4000
		default:
			f.sw |= 0x0400
		}
		if math.Signbit(v) {
			f.sw |= 0x0200
		}
	case x86asm.FFREE:
	case x86asm.FINCSTP:
		f.top = (f.top + 1) & 7
	case x86asm.FDECSTP:
		f.top = (f.top - 1) & 7
	case x86asm.FNINIT:
		*f = fpu{}
		c.FPUCW = 0x37F
	case x86asm.FLDCW:
		c.FPUCW = uint16(c.load(in, a0, 2))
	case x86asm.FNSTCW:
		c.store(in, a0, 2, uint32(c.FPUCW))
	case x86asm.FNSTSW:
		c.store(in, a0, 2, f.status())
	case x86asm.FNCLEX:
		f.sw &^= 0x80FF
	default:
		return false
	}
	return true
}

// rawLoad captures the exact bits of a 64-bit integer or 80-bit memory operand.
func (c *CPU) rawLoad(in *x86asm.Inst, a x86asm.Arg, integer bool) rawVal {
	m, ok := a.(x86asm.Mem)
	if !ok {
		return rawVal{}
	}
	n := memBytes(in)
	var r rawVal
	switch {
	case integer && n == 8:
		r.kind = rawInt64
	case !integer && n == 10:
		r.kind = rawExt80
	default:
		return rawVal{}
	}
	copy(r.b[:], c.ReadBytes(c.ea(m), n))
	return r
}

// rawStore writes exact bits when the register still holds an unchanged
// 64-bit integer or 80-bit value and the store has a matching format.
func (c *CPU) rawStore(in *x86asm.Inst, a x86asm.Arg, r rawVal, integer bool) bool {
	m, ok := a.(x86asm.Mem)
	if !ok || r.kind == 0 {
		return false
	}
	n := memBytes(in)
	switch {
	case integer && n == 8 && r.kind == rawInt64,
		!integer && n == 10 && r.kind == rawExt80:
		c.WriteBytes(c.ea(m), r.b[:n])
		return true
	case !integer && n == 10 && r.kind == rawInt64:
		// Integer to extended is exact: 64-bit mantissa.
		v := int64(uint64(r.b[0]) | uint64(r.b[1])<<8 | uint64(r.b[2])<<16 | uint64(r.b[3])<<24 |
			uint64(r.b[4])<<32 | uint64(r.b[5])<<40 | uint64(r.b[6])<<48 | uint64(r.b[7])<<56)
		var out [10]byte
		if v != 0 {
			se := uint16(0)
			u := uint64(v)
			if v < 0 {
				se = 0x8000
				u = uint64(-v)
			}
			e := 63
			for u&(1<<63) == 0 {
				u <<= 1
				e--
			}
			se |= uint16(16383 + e)
			for i := 0; i < 8; i++ {
				out[i] = byte(u >> (8 * i))
			}
			out[8], out[9] = byte(se), byte(se>>8)
		}
		c.WriteBytes(c.ea(m), out[:])
		return true
	}
	return false
}

func ext80ToFloat(mant uint64, se uint16) float64 {
	exp := int(se & 0x7FFF)
	sign := se&0x8000 != 0
	var v float64
	switch {
	case exp == 0 && mant == 0:
		v = 0
	case exp == 0x7FFF:
		if mant<<1 == 0 {
			v = math.Inf(1)
		} else {
			v = math.NaN()
		}
	default:
		v = math.Ldexp(float64(mant), exp-16383-63)
	}
	if sign {
		v = -v
	}
	return v
}

func floatToExt80(v float64) (uint64, uint16) {
	var se uint16
	if math.Signbit(v) {
		se = 0x8000
		v = -v
	}
	switch {
	case v == 0:
		return 0, se
	case math.IsInf(v, 0):
		return 1 << 63, se | 0x7FFF
	case math.IsNaN(v):
		return 0xC000000000000000, se | 0x7FFF
	}
	frac, exp := math.Frexp(v) // v = frac * 2^exp, frac in [0.5,1)
	mant := uint64(math.Ldexp(frac, 64))
	return mant, se | uint16(exp-1+16383)
}
