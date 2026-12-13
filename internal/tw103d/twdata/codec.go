package twdata

import (
	"encoding/binary"
	"fmt"
	"math"

	"golang.org/x/text/encoding/charmap"
)

// The Turbo Pascal encodings 1.03d's records are made of. All integers
// are little-endian.

// Word reads an unsigned 16-bit integer (a Pascal word) at at.
func Word(b []byte, at int) int { return int(binary.LittleEndian.Uint16(b[at:])) }

// Int16 reads a signed 16-bit integer (a Pascal integer) at at.
func Int16(b []byte, at int) int { return int(int16(binary.LittleEndian.Uint16(b[at:]))) }

// putWord writes n as a word at at, refusing what a word can't hold.
func putWord(b []byte, at, n int) error {
	if n < 0 || n > math.MaxUint16 {
		return fmt.Errorf("%d is out of range 0-65535 at offset %d", n, at)
	}
	binary.LittleEndian.PutUint16(b[at:], uint16(n))
	return nil
}

// putInt16 writes n as a Pascal integer at at.
func putInt16(b []byte, at, n int) error {
	if n < math.MinInt16 || n > math.MaxInt16 {
		return fmt.Errorf("%d is out of range -32768-32767 at offset %d", n, at)
	}
	binary.LittleEndian.PutUint16(b[at:], uint16(int16(n)))
	return nil
}

// Real48Size is the bytes a Turbo Pascal Real takes.
const Real48Size = 6

// Real48 decodes a Turbo Pascal Real (6 bytes, little-endian): an
// exponent byte biased by 129 (0 means zero), then a 39-bit mantissa
// with the sign in the top bit of the last byte.
func Real48(b []byte) float64 {
	if len(b) < Real48Size || b[0] == 0 {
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

// putReal48 encodes v as a Turbo Pascal Real at b. A value the bytes
// already hold is left as stored: a zero's mantissa may hold leftovers,
// and rewriting it would change bytes that mean nothing.
func putReal48(b []byte, v float64) {
	if Real48(b) == v {
		return
	}
	if v == 0 {
		clear(b[:Real48Size])
		return
	}
	neg := v < 0
	frac, exp := math.Frexp(math.Abs(v)) // v = frac * 2^exp, frac in [0.5, 1)
	m := uint64(math.Round((frac*2 - 1) * (1 << 39)))
	if m == 1<<39 { // rounded up to the next power of two
		m, exp = 0, exp+1
	}
	b[0] = byte(exp - 1 + 129)
	for i := 1; i <= 5; i++ {
		b[i] = byte(m >> (8 * (i - 1)))
	}
	b[5] &= 0x7F
	if neg {
		b[5] |= 0x80
	}
}

// PutReal48 encodes v as a Turbo Pascal Real at b, rounding to nearest.
func PutReal48(b []byte, v float64) { putReal48(b, v) }

// Credits is a Real48 amount as the game shows it: whole credits. The
// game keeps fractions (from trades and interest) and cuts them off.
func Credits(v float64) int64 { return int64(math.Floor(v + 1e-6)) }

// PString decodes a Turbo Pascal string: a length byte, then the text
// in code page 437. Bytes past the length are leftovers and ignored.
func PString(b []byte) string {
	if len(b) == 0 {
		return ""
	}
	n := min(int(b[0]), len(b)-1)
	s, err := charmap.CodePage437.NewDecoder().Bytes(b[1 : 1+n])
	if err != nil {
		return string(b[1 : 1+n])
	}
	return string(s)
}

// putPString writes s as a string[max] at b (max+1 bytes). A string the
// bytes already hold is left as stored, leftovers and all.
func putPString(b []byte, max int, s string) error {
	if PString(b[:max+1]) == s {
		return nil
	}
	enc, err := charmap.CodePage437.NewEncoder().Bytes([]byte(s))
	if err != nil {
		return fmt.Errorf("%q: %w", s, err)
	}
	if len(enc) > max {
		return fmt.Errorf("%q is longer than %d characters", s, max)
	}
	clear(b[:max+1])
	b[0] = byte(len(enc))
	copy(b[1:], enc)
	return nil
}
