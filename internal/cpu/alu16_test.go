package cpu

import (
	"math/rand"
	"os"
	"testing"
)

// alu8 and alu16 must match the general alu exactly, flags included.
// Every byte pair is checked; words are sampled (edges and random
// pairs) unless ALU16_ALL is set, which checks all 2^32 pairs per op.
func TestALU8(t *testing.T) {
	for _, fin := range []uint16{0, FlagCF, 0xFFFF, 0xFFFF &^ FlagCF} {
		for op := 0; op < 8; op++ {
			for a := uint32(0); a < 0x100; a++ {
				for b := uint32(0); b < 0x100; b++ {
					// bits above the width must be ignored
					x, y := &CPU{Flags: fin}, &CPU{Flags: fin}
					r1, r2 := x.alu(op, a|0xABCD1200, b|0x01234500, 1), y.alu8(op, a|0xABCD1200, b|0x01234500)
					if r1 != r2 || x.Flags != y.Flags {
						t.Fatalf("op %d %02X,%02X flags %04X: %X/%04X, want %X/%04X", op, a, b, fin, r2, y.Flags, r1, x.Flags)
					}
				}
			}
		}
	}
}

func TestALU16(t *testing.T) {
	check := func(op int, a, b uint32, fin uint16) {
		x, y := &CPU{Flags: fin}, &CPU{Flags: fin}
		r1, r2 := x.alu(op, a, b, 2), y.alu16(op, a, b)
		if r1 != r2 || x.Flags != y.Flags {
			t.Fatalf("op %d %04X,%04X flags %04X: %X/%04X, want %X/%04X", op, a, b, fin, r2, y.Flags, r1, x.Flags)
		}
	}
	fins := []uint16{0, FlagCF, 0xFFFF, 0xFFFF &^ FlagCF}
	if os.Getenv("ALU16_ALL") != "" {
		for op := 0; op < 8; op++ {
			for a := uint32(0); a < 0x10000; a++ {
				for b := uint32(0); b < 0x10000; b++ {
					check(op, a, b, fins[(a^b)&3])
				}
			}
		}
		return
	}
	edges := []uint32{0, 1, 2, 0x7F, 0x80, 0xFF, 0x100, 0x7FFE, 0x7FFF, 0x8000, 0x8001, 0xFFFE, 0xFFFF, 0xFFFF8000, 0xFFFFFFFF}
	rng := rand.New(rand.NewSource(1))
	for op := 0; op < 8; op++ {
		for _, fin := range fins {
			for _, a := range edges {
				for _, b := range edges {
					check(op, a, b, fin)
				}
			}
			for i := 0; i < 200000; i++ {
				check(op, uint32(rng.Intn(0x10000)), uint32(rng.Intn(0x10000)), fin)
			}
		}
	}
}

func TestIncDec16(t *testing.T) {
	for _, fin := range []uint16{0, FlagCF, 0xFFFF, 0xFFFF &^ FlagCF} {
		for v := uint32(0); v < 0x10000; v++ {
			x, y := &CPU{Flags: fin}, &CPU{Flags: fin}
			if r1, r2 := x.inc(v, 2), y.inc16(v); r1 != r2 || x.Flags != y.Flags {
				t.Fatalf("inc %04X flags %04X: %X/%04X, want %X/%04X", v, fin, r2, y.Flags, r1, x.Flags)
			}
			x.Flags, y.Flags = fin, fin
			if r1, r2 := x.dec(v, 2), y.dec16(v); r1 != r2 || x.Flags != y.Flags {
				t.Fatalf("dec %04X flags %04X: %X/%04X, want %X/%04X", v, fin, r2, y.Flags, r1, x.Flags)
			}
		}
	}
}
