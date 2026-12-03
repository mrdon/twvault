package x87

import (
	"encoding/binary"
	"math"
	"testing"
)

// A 64-bit integer above 2^53 survives FILD/FISTP qword (Delphi copies
// 8-byte records through the FPU this way), and FILD/FSTP tbyte converts
// it exactly too.
func TestInt64RoundTripsExactly(t *testing.T) {
	f := New()
	const v = int64(0x7123456789ABCDEF)
	f.LoadInt64(v)
	if got := f.Int64(); got != v {
		t.Fatalf("FISTP qword = %#x, want %#x", got, v)
	}
	f.PushST(0) // FLD ST(0) keeps the bits
	f.Exchange(1)
	if got := f.Int64(); got != v {
		t.Fatalf("after FLD ST0/FXCH = %#x", got)
	}
	b := f.Ext80()
	mant, se := binary.LittleEndian.Uint64(b[:]), binary.LittleEndian.Uint16(b[8:])
	if want, wse := Int64ToExt80(v); mant != want || se != wse {
		t.Fatalf("FSTP tbyte = %#x/%#x, want %#x/%#x", mant, se, want, wse)
	}
	f.Set(0, f.Get(0)+0) // any change drops the exact bits
	if got := f.Int64(); got == v {
		t.Fatal("exact bits kept after the register changed")
	}
}

// An 80-bit value loads and stores back bit for bit, even one float64
// can't hold.
func TestExt80RoundTripsExactly(t *testing.T) {
	f := New()
	in := ext80Bytes(0xC90FDAA22168C235, 0x4000) // pi to 64 bits
	f.LoadExt80(in[:])
	if got := f.Ext80(); got != in {
		t.Fatalf("FSTP tbyte = % x, want % x", got, in)
	}
}

func TestExt80Denormal(t *testing.T) {
	// The smallest positive denormal: exponent field 0 counts as 1.
	if got, want := Ext80ToFloat(1<<62, 0), math.Ldexp(1, 1-16383-1); got != want {
		t.Fatalf("denormal = %g, want %g", got, want)
	}
}

func TestBCD(t *testing.T) {
	f := New()
	f.Push(-1234567)
	b := f.BCD()
	want := [10]byte{0x67, 0x45, 0x23, 0x01, 9: 0x80}
	if b != want {
		t.Fatalf("FBSTP = % x, want % x", b, want)
	}
	f.LoadBCD(b[:])
	if got := f.Get(0); got != -1234567 {
		t.Fatalf("FBLD = %g", got)
	}
	f.Push(1e19)
	if b := f.BCD(); b[9] != 0xFF || f.SW&IE == 0 {
		t.Fatalf("out of range: % x, IE %v", b, f.SW&IE != 0)
	}
}

func TestStackFaults(t *testing.T) {
	f := New()
	for i := 0; i < 8; i++ {
		f.Push(float64(i))
	}
	f.LoadInt64(1 << 60) // overflow: ST0 becomes NaN, no exact bits
	if !math.IsNaN(f.Get(0)) || f.SW&SF == 0 {
		t.Fatalf("overflow: st0=%g sw=%#x", f.Get(0), f.SW)
	}
	if got := f.Int64(); got != math.MinInt64 {
		t.Fatalf("FISTP of the overflow NaN = %#x, want integer indefinite", got)
	}
}

func TestPartialRemainderQuotientBits(t *testing.T) {
	f := New()
	f.Push(3)  // ST1: divisor
	f.Push(17) // ST0: 17 = 5*3 + 2
	f.PartialRemainder(false)
	// quotient 5 = 101b: C1 (bit 0) and C0 (bit 2)
	if f.Get(0) != 2 || f.SW&(C0|C1|C3) != C0|C1 {
		t.Fatalf("FPREM: st0=%g sw=%#x", f.Get(0), f.SW)
	}
	f.Set(0, 17)
	f.PartialRemainder(true) // 17 = 6*3 - 1
	if f.Get(0) != -1 {
		t.Fatalf("FPREM1: st0=%g", f.Get(0))
	}
}
