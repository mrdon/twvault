package x87

import "math"

// Round applies the control word's rounding mode to v.
func (f *FPU) Round(v float64) float64 {
	switch (f.CW >> 10) & 3 {
	case 0:
		return math.RoundToEven(v)
	case 1:
		return math.Floor(v)
	case 2:
		return math.Ceil(v)
	}
	return math.Trunc(v)
}

// ToInt rounds v per the control word and converts it to an integer of
// the given bit size, returning the "integer indefinite" value when it
// does not fit.
func (f *FPU) ToInt(v float64, bits uint) int64 {
	r := f.Round(v)
	lim := math.Ldexp(1, int(bits-1))
	if math.IsNaN(r) || r >= lim || r < -lim {
		f.SW |= IE
		return -1 << (bits - 1)
	}
	if r != v {
		f.SW |= PE
	}
	return int64(r)
}

// Compare sets C3/C2/C0 from comparing a with b (FCOM, FTST, ...).
func (f *FPU) Compare(a, b float64) {
	f.SW &^= CC
	switch {
	case math.IsNaN(a) || math.IsNaN(b):
		f.SW |= C3 | C2 | C0
	case a < b:
		f.SW |= C0
	case a == b:
		f.SW |= C3
	}
}

// Arithmetic operations in D8-group order (reg field).
const (
	OpAdd  = 0
	OpMul  = 1
	OpSub  = 4
	OpSubR = 5
	OpDiv  = 6
	OpDivR = 7
)

// Arith performs one of the D8-group operations: dst op src.
func (f *FPU) Arith(op byte, dst, src float64) float64 {
	switch op {
	case OpAdd:
		return dst + src
	case OpMul:
		return dst * src
	case OpSub:
		return dst - src
	case OpSubR:
		return src - dst
	case OpDiv:
		return f.divide(dst, src)
	case OpDivR:
		return f.divide(src, dst)
	}
	return dst
}

func (f *FPU) divide(a, b float64) float64 {
	if b == 0 {
		if a == 0 || math.IsNaN(a) {
			f.SW |= IE
		} else {
			f.SW |= ZE
		}
	}
	return a / b
}

// Examine is FXAM.
func (f *FPU) Examine() {
	f.SW &^= CC
	v := f.St[f.Top]
	if math.Signbit(v) {
		f.SW |= C1
	}
	switch {
	case f.Tag[f.Top] == TagEmpty:
		f.SW |= C3 | C0
	case math.IsNaN(v):
		f.SW |= C0
	case math.IsInf(v, 0):
		f.SW |= C2 | C0
	case v == 0:
		f.SW |= C3
	case math.Abs(v) < 0x1p-1022:
		f.SW |= C3 | C2
	default:
		f.SW |= C2
	}
}

// PartialRemainder is FPREM (truncating) and FPREM1 (IEEE). The
// reduction always completes, so C2 is left clear; C0, C3 and C1 get the
// low quotient bits.
func (f *FPU) PartialRemainder(ieee bool) {
	a, b := f.Get(0), f.Get(1)
	f.SW &^= C2
	if b == 0 || math.IsInf(a, 0) || math.IsNaN(a) || math.IsNaN(b) {
		f.SW |= IE
		f.Set(0, math.NaN())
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
	f.Set(0, r)
	qi := uint64(math.Abs(q))
	f.SW &^= C0 | C1 | C3
	if qi&1 != 0 {
		f.SW |= C1
	}
	if qi&2 != 0 {
		f.SW |= C3
	}
	if qi&4 != 0 {
		f.SW |= C0
	}
}

// Constants loads FLD1, FLDL2T, FLDL2E, FLDPI, FLDLG2, FLDLN2, FLDZ in
// D9 E8-EE order.
var Constants = [7]float64{1, math.Log2(10), math.Log2E, math.Pi, math.Log10(2), math.Ln2, 0}

// D9 F0-FF operations, by the opcode's low four bits.
const (
	F2XM1   = 0
	FYL2X   = 1
	FPTAN   = 2
	FPATAN  = 3
	FXTRACT = 4
	FPREM1  = 5
	FDECSTP = 6
	FINCSTP = 7
	FPREM   = 8
	FYL2XP1 = 9
	FSQRT   = 10
	FSINCOS = 11
	FRNDINT = 12
	FSCALE  = 13
	FSIN    = 14
	FCOS    = 15
)

// Transcend runs one of the D9 F0-FF operations.
func (f *FPU) Transcend(n byte) {
	f.SW &^= C1 | C2
	switch n {
	case F2XM1:
		f.Set(0, math.Exp2(f.Get(0))-1)
	case FYL2X:
		f.Set(1, f.Get(1)*math.Log2(f.Get(0)))
		f.Pop()
	case FPTAN:
		f.Set(0, math.Tan(f.Get(0)))
		f.Push(1)
	case FPATAN:
		f.Set(1, math.Atan2(f.Get(1), f.Get(0)))
		f.Pop()
	case FXTRACT:
		v := f.Get(0)
		if v == 0 {
			f.SW |= ZE
			f.Set(0, math.Inf(-1))
			f.Push(v)
			break
		}
		fr, exp := math.Frexp(v)
		f.Set(0, float64(exp-1))
		f.Push(fr * 2)
	case FPREM1, FPREM:
		f.PartialRemainder(n == FPREM1)
	case FDECSTP:
		f.DecTop()
	case FINCSTP:
		f.IncTop()
	case FYL2XP1:
		f.Set(1, f.Get(1)*math.Log2(1+f.Get(0)))
		f.Pop()
	case FSQRT:
		v := f.Get(0)
		if v < 0 {
			f.SW |= IE
		}
		f.Set(0, math.Sqrt(v))
	case FSINCOS:
		v := f.Get(0)
		f.Set(0, math.Sin(v))
		f.Push(math.Cos(v))
	case FRNDINT:
		f.Set(0, f.Round(f.Get(0)))
	case FSCALE:
		f.Set(0, math.Ldexp(f.Get(0), int(math.Max(-1e5, math.Min(1e5, math.Trunc(f.Get(1)))))))
	case FSIN:
		f.Set(0, math.Sin(f.Get(0)))
	case FCOS:
		f.Set(0, math.Cos(f.Get(0)))
	}
}
