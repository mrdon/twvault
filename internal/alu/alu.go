// Package alu is the x86 integer arithmetic shared by the real-mode
// interpreter (internal/cpu) and the Win32 one (internal/w32): results
// and the status flags they set, as pure functions. Flags are a FLAGS
// word (the low 16 bits of EFLAGS); each operation takes the flags in
// and returns them out, changing only the bits the instruction defines.
//
// The behaviour is internal/cpu's, which is checked instruction by
// instruction against the SingleStepTests suites.
package alu

import "math/bits"

// Status flag bits.
const (
	CF uint16 = 1 << 0
	PF uint16 = 1 << 2
	AF uint16 = 1 << 4
	ZF uint16 = 1 << 6
	SF uint16 = 1 << 7
	OF uint16 = 1 << 11

	Status = CF | PF | AF | ZF | SF | OF
)

// Width returns the value mask and sign bit for an operand of sz bytes.
func Width(sz int) (mask, sign uint32) {
	switch sz {
	case 1:
		return 0xFF, 0x80
	case 2:
		return 0xFFFF, 0x8000
	}
	return 0xFFFFFFFF, 0x80000000
}

// SignExtend widens a value of sz bytes to 64 bits.
func SignExtend(v uint32, sz int) int64 {
	switch sz {
	case 1:
		return int64(int8(v))
	case 2:
		return int64(int16(v))
	}
	return int64(int32(v))
}

// flagIf is f when on, else 0.
func flagIf(f uint16, on bool) uint16 {
	if on {
		return f
	}
	return 0
}

// SZP returns ZF, SF and PF for a result of sz bytes.
func SZP(res uint32, sz int) uint16 {
	mask, sign := Width(sz)
	res &= mask
	return flagIf(ZF, res == 0) | flagIf(SF, res&sign != 0) |
		flagIf(PF, bits.OnesCount8(uint8(res))%2 == 0)
}

// Add is ADD (carry false) and ADC.
func Add(a, b uint32, carry bool, sz int, f uint16) (uint32, uint16) {
	mask, sign := Width(sz)
	a, b = a&mask, b&mask
	c := uint32(0)
	if carry {
		c = 1
	}
	res := (a + b + c) & mask
	return res, f&^Status | SZP(res, sz) |
		flagIf(CF, uint64(a)+uint64(b)+uint64(c) > uint64(mask)) |
		flagIf(AF, (a^b^res)&0x10 != 0) |
		flagIf(OF, (^(a^b))&(a^res)&sign != 0)
}

// Sub is SUB and CMP (borrow false) and SBB.
func Sub(a, b uint32, borrow bool, sz int, f uint16) (uint32, uint16) {
	mask, sign := Width(sz)
	a, b = a&mask, b&mask
	c := uint32(0)
	if borrow {
		c = 1
	}
	res := (a - b - c) & mask
	return res, f&^Status | SZP(res, sz) |
		flagIf(CF, uint64(a) < uint64(b)+uint64(c)) |
		flagIf(AF, (a^b^res)&0x10 != 0) |
		flagIf(OF, (a^b)&(a^res)&sign != 0)
}

// Logic sets the flags for an AND, OR, XOR or TEST result.
func Logic(res uint32, sz int, f uint16) (uint32, uint16) {
	mask, _ := Width(sz)
	res &= mask
	return res, f&^Status | SZP(res, sz)
}

// Inc and Dec leave CF alone.
func Inc(v uint32, sz int, f uint16) (uint32, uint16) {
	r, nf := Add(v, 1, false, sz, f)
	return r, nf&^CF | f&CF
}

func Dec(v uint32, sz int, f uint16) (uint32, uint16) {
	r, nf := Sub(v, 1, false, sz, f)
	return r, nf&^CF | f&CF
}

// Neg is NEG: 0 - v, with CF set unless v is 0.
func Neg(v uint32, sz int, f uint16) (uint32, uint16) {
	mask, _ := Width(sz)
	r, nf := Sub(0, v, false, sz, f)
	return r, nf&^CF | flagIf(CF, v&mask != 0)
}

// Shift operations in group-2 order (ModRM reg field).
const (
	ROL = iota
	ROR
	RCL
	RCR
	SHL
	SHR
	SAL
	SAR
)

// Shift performs a group-2 rotate or shift of v by count (masked to 5
// bits, as on the 80186 and later). A count of 0 changes nothing.
func Shift(op int, v, count uint32, sz int, f uint16) (uint32, uint16) {
	mask, sign := Width(sz)
	nbits := uint32(sz) * 8
	count &= 0x1F
	v &= mask
	if count == 0 {
		return v, f
	}
	switch op {
	case ROL:
		n := count % nbits
		v = (v<<n | v>>(nbits-n)) & mask
		cf := v&1 != 0
		f = f&^(CF|OF) | flagIf(CF, cf) | flagIf(OF, (v&sign != 0) != cf)
	case ROR:
		n := count % nbits
		v = (v>>n | v<<(nbits-n)) & mask
		f = f&^(CF|OF) | flagIf(CF, v&sign != 0) |
			flagIf(OF, (v&sign != 0) != (v&(sign>>1) != 0))
	case RCL:
		cf := f&CF != 0
		for i := uint32(0); i < count; i++ {
			hi := v&sign != 0
			v = (v << 1) & mask
			if cf {
				v |= 1
			}
			cf = hi
		}
		f = f&^(CF|OF) | flagIf(CF, cf) | flagIf(OF, (v&sign != 0) != cf)
	case RCR:
		cf := f&CF != 0
		for i := uint32(0); i < count; i++ {
			lo := v&1 != 0
			v >>= 1
			if cf {
				v |= sign
			}
			cf = lo
		}
		f = f&^(CF|OF) | flagIf(CF, cf) |
			flagIf(OF, (v&sign != 0) != (v&(sign>>1) != 0))
	case SHL, SAL:
		var cf bool
		if count <= nbits {
			cf = (v>>(nbits-count))&1 != 0
		}
		v = (v << count) & mask
		f = f&^Status | SZP(v, sz) | flagIf(CF, cf) | flagIf(OF, (v&sign != 0) != cf)
	case SHR:
		var cf bool
		if count <= nbits {
			cf = (v>>(count-1))&1 != 0
		}
		// OF reflects the final single-bit step: MSB of the value before it.
		of := count <= nbits && (v>>(count-1))&sign != 0
		if count >= nbits {
			v = 0
		} else {
			v >>= count
		}
		f = f&^Status | SZP(v, sz) | flagIf(CF, cf) | flagIf(OF, of)
	case SAR:
		sv := int32(SignExtend(v, sz))
		n := min(count, nbits)
		cf := (sv>>(n-1))&1 != 0
		v = uint32(sv>>n) & mask
		f = f&^Status | SZP(v, sz) | flagIf(CF, cf)
	}
	return v, f
}

// DoubleShift is SHLD (right false) and SHRD: dst shifted by n with bits
// from src coming in. 16-bit counts above 16 shift through src again,
// as the 386 does.
func DoubleShift(right bool, dst, src, n uint32, sz int, f uint16) (uint32, uint16) {
	nbits := uint32(sz) * 8
	n &= 31
	if n == 0 {
		return dst, f
	}
	mask, sign := Width(sz)
	d, s := uint64(dst&mask), uint64(src&mask)
	var res uint64
	var cf bool
	if right {
		wide := s<<nbits | d
		if sz == 2 {
			wide = s<<32 | wide
		}
		res = wide >> n
		cf = (wide>>(n-1))&1 != 0
	} else {
		wide := d<<nbits | s
		width := 2 * nbits
		if sz == 2 {
			wide = wide<<16 | s
			width = 48
		}
		res = wide << n >> (width - nbits)
		cf = (wide>>(width-n))&1 != 0
	}
	r := uint32(res) & mask
	return r, f&^(CF|OF|ZF|SF|PF) | SZP(r, sz) | flagIf(CF, cf) |
		flagIf(OF, (r^uint32(d))&sign != 0)
}

// Cond evaluates a condition code (the low nibble of Jcc 70-7F, SETcc,
// CMOVcc).
func Cond(cc byte, f uint16) bool {
	var r bool
	switch cc >> 1 {
	case 0:
		r = f&OF != 0
	case 1:
		r = f&CF != 0
	case 2:
		r = f&ZF != 0
	case 3:
		r = f&(CF|ZF) != 0
	case 4:
		r = f&SF != 0
	case 5:
		r = f&PF != 0
	case 6:
		r = (f&SF != 0) != (f&OF != 0)
	case 7:
		r = f&ZF != 0 || (f&SF != 0) != (f&OF != 0)
	}
	if cc&1 != 0 {
		return !r
	}
	return r
}

// Mul is MUL and one-operand IMUL: a*b as a double-width (hi:lo) result.
// CF and OF are set when hi is significant; SF, ZF and PF follow lo.
func Mul(a, b uint32, sz int, signed bool, f uint16) (lo, hi uint32, nf uint16) {
	mask, _ := Width(sz)
	nbits := uint(sz) * 8
	var ov bool
	if signed {
		p := SignExtend(a, sz) * SignExtend(b, sz)
		lo, hi = uint32(p)&mask, uint32(uint64(p)>>nbits)&mask
		ov = p != SignExtend(lo, sz)
	} else {
		p := uint64(a&mask) * uint64(b&mask)
		lo, hi = uint32(p)&mask, uint32(p>>nbits)&mask
		ov = hi != 0
	}
	return lo, hi, f&^(CF|OF|ZF|SF|PF) | SZP(lo, sz) | flagIf(CF|OF, ov)
}

// Div is DIV and IDIV of the double-width hi:lo by d; ok is false when
// the CPU would raise a divide error (d is 0 or the quotient overflows).
func Div(hi, lo, d uint32, sz int, signed bool) (q, r uint32, ok bool) {
	mask, _ := Width(sz)
	nbits := uint(sz) * 8
	n := uint64(hi&mask)<<nbits | uint64(lo&mask)
	d &= mask
	if d == 0 {
		return 0, 0, false
	}
	if !signed {
		qq := n / uint64(d)
		if qq > uint64(mask) {
			return 0, 0, false
		}
		return uint32(qq), uint32(n % uint64(d)), true
	}
	sn := int64(n)
	if sz < 4 {
		sn = int64(n<<(64-2*nbits)) >> (64 - 2*nbits) // sign-extend the dividend
	}
	sd := SignExtend(d, sz)
	if sn == -1<<63 && sd == -1 {
		return 0, 0, false
	}
	qq := sn / sd
	if lim := int64(1) << (nbits - 1); qq >= lim || qq < -lim {
		return 0, 0, false
	}
	return uint32(qq) & mask, uint32(sn%sd) & mask, true
}
