package x87

import (
	"encoding/binary"
	"math"
)

// exact keeps the bits behind a register that float64 can't hold
// exactly: a 64-bit integer or an 80-bit real, as loaded and not since
// changed.
type exact struct {
	kind byte // 0 none, exactInt64, exactExt80
	b    [10]byte
}

const (
	exactInt64 = 1
	exactExt80 = 2
)

// LoadInt64 is FILD qword.
func (f *FPU) LoadInt64(v int64) {
	if f.push(float64(v)) {
		f.raw[f.Top].kind = exactInt64
		binary.LittleEndian.PutUint64(f.raw[f.Top].b[:], uint64(v))
	}
}

// Int64 is the value FIST qword stores from ST(0): its exact bits if it
// was loaded from a 64-bit integer, else rounded per the control word.
func (f *FPU) Int64() int64 {
	if r := f.raw[f.Top]; r.kind == exactInt64 && f.Tag[f.Top] != TagEmpty {
		return int64(binary.LittleEndian.Uint64(r.b[:]))
	}
	return f.ToInt(f.Get(0), 64)
}

// LoadExt80 is FLD tbyte from the 10 bytes b.
func (f *FPU) LoadExt80(b []byte) {
	if f.push(Ext80ToFloat(binary.LittleEndian.Uint64(b), binary.LittleEndian.Uint16(b[8:]))) {
		f.raw[f.Top].kind = exactExt80
		copy(f.raw[f.Top].b[:], b[:10])
	}
}

// Ext80 is what FST tbyte stores from ST(0), exactly when it can be.
func (f *FPU) Ext80() [10]byte {
	var out [10]byte
	r := f.raw[f.Top]
	switch {
	case f.Tag[f.Top] == TagEmpty:
		f.Get(0) // flag the underflow
		out = ext80Bytes(FloatToExt80(math.NaN()))
	case r.kind == exactExt80:
		out = r.b
	case r.kind == exactInt64:
		out = ext80Bytes(Int64ToExt80(int64(binary.LittleEndian.Uint64(r.b[:]))))
	default:
		out = ext80Bytes(FloatToExt80(f.St[f.Top]))
	}
	return out
}

func ext80Bytes(mant uint64, se uint16) (b [10]byte) {
	binary.LittleEndian.PutUint64(b[:], mant)
	binary.LittleEndian.PutUint16(b[8:], se)
	return b
}

// Ext80ToFloat converts an 80-bit extended real to float64 (rounding to
// nearest).
func Ext80ToFloat(mant uint64, se uint16) float64 {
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
			exp = 1 // denormal: same scale as the smallest normal
		}
		v = math.Ldexp(float64(mant), exp-16383-63)
	}
	if neg {
		v = math.Copysign(v, -1)
	}
	return v
}

// FloatToExt80 converts a float64 to an 80-bit extended real (exactly).
func FloatToExt80(v float64) (mant uint64, se uint16) {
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
	return uint64(math.Ldexp(fr, 64)), se | uint16(exp-1+16383)
}

// Int64ToExt80 converts a 64-bit integer to an 80-bit real exactly (the
// mantissa has 64 bits).
func Int64ToExt80(v int64) (mant uint64, se uint16) {
	if v == 0 {
		return 0, 0
	}
	u := uint64(v)
	if v < 0 {
		se = 0x8000
		u = -u
	}
	e := 63
	for u&(1<<63) == 0 {
		u <<= 1
		e--
	}
	return u, se | uint16(16383+e)
}

// LoadBCD is FBLD from the 10 bytes b (18-digit packed BCD).
func (f *FPU) LoadBCD(b []byte) {
	var v float64
	for i := 8; i >= 0; i-- {
		v = v*100 + float64(b[i]>>4)*10 + float64(b[i]&0xF)
	}
	if b[9]&0x80 != 0 {
		v = -v
	}
	f.Push(v)
}

// BCD is what FBSTP stores from ST(0): 18-digit packed BCD of the value
// rounded per the control word (exact for a 64-bit integer load), or the
// BCD indefinite when it doesn't fit.
func (f *FPU) BCD() [10]byte {
	var mag uint64
	var neg bool
	if r := f.raw[f.Top]; r.kind == exactInt64 && f.Tag[f.Top] != TagEmpty {
		v := int64(binary.LittleEndian.Uint64(r.b[:]))
		neg, mag = v < 0, uint64(v)
		if neg {
			mag = -mag
		}
	} else {
		r := f.Round(f.Get(0))
		neg = math.Signbit(r)
		if math.IsNaN(r) || math.Abs(r) >= 1e18 {
			mag = math.MaxUint64
		} else {
			mag = uint64(math.Abs(r))
		}
	}
	var out [10]byte
	if mag >= 1e18 {
		f.SW |= IE
		out[7], out[8], out[9] = 0xC0, 0xFF, 0xFF
		return out
	}
	for i := 0; i < 9; i++ {
		d := mag % 100
		mag /= 100
		out[i] = byte(d/10)<<4 | byte(d%10)
	}
	if neg {
		out[9] = 0x80
	}
	return out
}
