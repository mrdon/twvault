package alu

import "testing"

// The rotate formulas match rotating a bit at a time, flags included.
func TestRotateMatchesBitwise(t *testing.T) {
	for _, sz := range []int{1, 2, 4} {
		mask, sign := Width(sz)
		for _, v := range []uint32{0, 1, 0x80, 0x81, 0x8001, 0x12345678, 0x80000001, 0xFFFFFFFF} {
			for count := uint32(1); count < 32; count++ {
				want := v & mask
				for i := uint32(0); i < count; i++ {
					want = (want<<1 | want&sign/sign) & mask
				}
				got, f := Shift(ROL, v, count, sz, 0)
				wcf := want&1 != 0
				if got != want || (f&CF != 0) != wcf || (f&OF != 0) != ((want&sign != 0) != wcf) {
					t.Fatalf("ROL sz=%d v=%#x n=%d: %#x f=%#x, want %#x", sz, v, count, got, f, want)
				}
				back, _ := Shift(ROR, got, count, sz, 0)
				if back != v&mask {
					t.Fatalf("ROR sz=%d n=%d undid %#x to %#x, want %#x", sz, count, got, back, v&mask)
				}
			}
		}
	}
}

func TestDiv(t *testing.T) {
	for _, tc := range []struct {
		hi, lo, d uint32
		sz        int
		signed    bool
		q, r      uint32
		ok        bool
	}{
		{0, 100, 7, 1, false, 14, 2, true},
		{0xFF, 0x9C, 7, 1, true, 0xF2, 0xFE, true}, // -100/7 = -14 r -2
		{1, 0, 1, 1, false, 0, 0, false},           // AX=0x100 / 1: quotient overflow
		{0xFF, 0x80, 0xFF, 1, true, 0, 0, false},   // -128/-1 overflows
		{0, 5, 0, 4, false, 0, 0, false},           // divide by zero
		{1, 0, 2, 4, false, 0x80000000, 0, true},
		{0xFFFFFFFF, 0xFFFFFFFE, 2, 4, true, 0xFFFFFFFF, 0, true}, // -2/2
	} {
		q, r, ok := Div(tc.hi, tc.lo, tc.d, tc.sz, tc.signed)
		if ok != tc.ok || ok && (q != tc.q || r != tc.r) {
			t.Errorf("Div(%#x:%#x / %#x, sz %d, signed %v) = %#x r %#x ok %v; want %#x r %#x ok %v",
				tc.hi, tc.lo, tc.d, tc.sz, tc.signed, q, r, ok, tc.q, tc.r, tc.ok)
		}
	}
}

func TestMul(t *testing.T) {
	lo, hi, f := Mul(0xFF, 0xFF, 1, true, 0) // -1 * -1 = 1
	if lo != 1 || hi != 0 || f&CF != 0 {
		t.Fatalf("imul8: %#x:%#x f=%#x", hi, lo, f)
	}
	lo, hi, f = Mul(0x10000, 0x10000, 4, false, 0)
	if lo != 0 || hi != 1 || f&(CF|OF) != CF|OF {
		t.Fatalf("mul32: %#x:%#x f=%#x", hi, lo, f)
	}
}
