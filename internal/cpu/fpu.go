package cpu

import "math"

// FPU is an 80387-compatible numeric coprocessor. Values are held as
// float64, so 80-bit extended precision is rounded to double precision;
// that is ample for Turbo Pascal programs, which mostly use Single, Double
// and Real. Exceptions only set status flags (as if masked).
type FPU struct {
	st  [8]float64
	tag [8]byte // per physical register: tagValid, tagZero, tagSpecial, tagEmpty
	top int
	CW  uint16
	SW  uint16 // without TOP; see status()

	// last instruction/operand pointers for FSTENV/FSAVE
	lastIP, lastCS, lastOp uint16
	lastDP, lastDS         uint16
}

const (
	tagValid = iota
	tagZero
	tagSpecial
	tagEmpty
)

// Status word bits.
const (
	fswIE = 1 << 0
	fswDE = 1 << 1
	fswZE = 1 << 2
	fswOE = 1 << 3
	fswUE = 1 << 4
	fswPE = 1 << 5
	fswSF = 1 << 6
	fswES = 1 << 7
	fswC0 = 1 << 8
	fswC1 = 1 << 9
	fswC2 = 1 << 10
	fswC3 = 1 << 14
	fswB  = 1 << 15

	fswCC = fswC0 | fswC1 | fswC2 | fswC3
)

// NewFPU returns a coprocessor in its FNINIT state.
func NewFPU() *FPU {
	f := &FPU{}
	f.init()
	return f
}

func (f *FPU) init() {
	f.CW = 0x037F
	f.SW = 0
	f.top = 0
	for i := range f.tag {
		f.tag[i] = tagEmpty
		f.st[i] = 0
	}
	f.lastIP, f.lastCS, f.lastOp, f.lastDP, f.lastDS = 0, 0, 0, 0, 0
}

func (f *FPU) status() uint16 {
	return f.SW&^(7<<11) | uint16(f.top&7)<<11
}

func (f *FPU) setStatus(v uint16) {
	f.SW = v &^ (7 << 11)
	f.top = int(v>>11) & 7
}

func tagOf(v float64) byte {
	switch {
	case v == 0:
		return tagZero
	case math.IsInf(v, 0) || math.IsNaN(v):
		return tagSpecial
	}
	return tagValid
}

func (f *FPU) tagWord() uint16 {
	var w uint16
	for i := 7; i >= 0; i-- {
		w = w<<2 | uint16(f.tag[i])
	}
	return w
}

func (f *FPU) setTagWord(w uint16) {
	for i := 0; i < 8; i++ {
		t := byte(w>>(2*i)) & 3
		if t != tagEmpty {
			t = tagOf(f.st[i])
		}
		f.tag[i] = t
	}
}

func (f *FPU) phys(i int) int { return (f.top + i) & 7 }

// get returns ST(i), flagging stack underflow if it is empty.
func (f *FPU) get(i int) float64 {
	p := f.phys(i)
	if f.tag[p] == tagEmpty {
		f.SW |= fswIE | fswSF
		f.SW &^= fswC1
		return math.NaN()
	}
	return f.st[p]
}

func (f *FPU) set(i int, v float64) {
	p := f.phys(i)
	f.st[p] = v
	f.tag[p] = tagOf(v)
}

func (f *FPU) empty(i int) bool { return f.tag[f.phys(i)] == tagEmpty }

func (f *FPU) push(v float64) {
	f.top = (f.top - 1) & 7
	if f.tag[f.top] != tagEmpty {
		f.SW |= fswIE | fswSF | fswC1
		v = math.NaN()
	}
	f.set(0, v)
}

func (f *FPU) pop() {
	f.tag[f.top] = tagEmpty
	f.top = (f.top + 1) & 7
}

// round applies the control word rounding mode to v.
func (f *FPU) round(v float64) float64 {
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

// toInt rounds v per the control word and converts it to an integer of the
// given bit size, returning the "integer indefinite" value when it does not
// fit.
func (f *FPU) toInt(v float64, bits uint) int64 {
	r := f.round(v)
	lim := math.Ldexp(1, int(bits-1))
	if math.IsNaN(r) || r >= lim || r < -lim {
		f.SW |= fswIE
		return -1 << (bits - 1)
	}
	if r != v {
		f.SW |= fswPE
	}
	return int64(r)
}

// compare sets C3/C2/C0 from comparing a with b.
func (f *FPU) compare(a, b float64) {
	f.SW &^= fswCC
	switch {
	case math.IsNaN(a) || math.IsNaN(b):
		f.SW |= fswC3 | fswC2 | fswC0
	case a < b:
		f.SW |= fswC0
	case a == b:
		f.SW |= fswC3
	}
}

// arith performs one of the eight D8-group operations: dst op src.
func (f *FPU) arith(op byte, dst, src float64) float64 {
	switch op {
	case 0:
		return dst + src
	case 1:
		return dst * src
	case 4:
		return dst - src
	case 5:
		return src - dst
	case 6:
		return f.divide(dst, src)
	case 7:
		return f.divide(src, dst)
	}
	return dst
}

func (f *FPU) divide(a, b float64) float64 {
	if b == 0 {
		if a == 0 || math.IsNaN(a) {
			f.SW |= fswIE
		} else {
			f.SW |= fswZE
		}
	}
	return a / b
}

// examine implements FXAM.
func (f *FPU) examine() {
	f.SW &^= fswCC
	v := f.st[f.top]
	if math.Signbit(v) {
		f.SW |= fswC1
	}
	switch {
	case f.tag[f.top] == tagEmpty:
		f.SW |= fswC3 | fswC0
	case math.IsNaN(v):
		f.SW |= fswC0
	case math.IsInf(v, 0):
		f.SW |= fswC2 | fswC0
	case v == 0:
		f.SW |= fswC3
	case math.Abs(v) < 0x1p-1022:
		f.SW |= fswC3 | fswC2
	default:
		f.SW |= fswC2
	}
}
