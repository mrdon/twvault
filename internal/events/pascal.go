package events

import "math"

// Helpers for decoding the Turbo Pascal records the TradeWars data files
// are made of.

// Real48 decodes a Turbo Pascal Real (6 bytes, little-endian): an
// exponent byte biased by 129 (0 means zero), then a 39-bit mantissa
// with the sign in the top bit of the last byte.
func Real48(b []byte) float64 {
	if len(b) < 6 || b[0] == 0 {
		return 0
	}
	var mant uint64
	for i := 4; i >= 1; i-- {
		mant = mant<<8 | uint64(b[i])
	}
	mant |= uint64(b[5]&0x7F) << 32
	v := (1 + float64(mant)/float64(uint64(1)<<39)) * math.Pow(2, float64(int(b[0])-129))
	if b[5]&0x80 != 0 {
		v = -v
	}
	return v
}

// PString decodes a Turbo Pascal string: a length byte, then the text.
// Bytes past the length are leftovers and ignored.
func PString(b []byte) string {
	if len(b) == 0 {
		return ""
	}
	n := min(int(b[0]), len(b)-1)
	return decode(b[1 : 1+n])
}
