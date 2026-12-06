package cpu

import (
	"bytes"
	"math/rand"
	"testing"
)

// refRepMove is REP MOVS/STOS done one iteration at a time with the
// general memory accessors, as stringOp's loop does it: the reference
// for repMoveStore.
func refRepMove(c *CPU, op byte, segOver int) {
	sz := 1 + int(op&1)
	c.segOver = segOver
	d := c.strDelta(sz)
	src := c.dataSeg()
	for c.R[CX] != 0 {
		si, di := uint32(c.R[SI]), uint32(c.R[DI])
		if op <= 0xA5 {
			c.writeMem(c.S[ES], di, sz, c.readMem(src, si, sz))
			c.R[SI] = uint16(si + d)
		} else {
			c.writeMem(c.S[ES], di, sz, c.gr(AX, sz))
		}
		c.R[DI] = uint16(di + d)
		c.R[CX]--
	}
}

// TestRepMoveStore checks REP MOVS/STOS against refRepMove, with the
// source and destination overlapping (which must smear byte by byte),
// offsets wrapping at 64K and addresses at 1MB.
func TestRepMoveStore(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	x, y := New(nullBus{}), New(nullBus{})
	rng.Read(x.Mem[:])
	for i := 0; i < 4000; i++ {
		op := []byte{0xA4, 0xA5, 0xAA, 0xAB}[rng.Intn(4)]
		var code []byte
		segOver := -1
		if rng.Intn(3) == 0 {
			p := []byte{0x26, 0x2E, 0x36, 0x3E}[rng.Intn(4)]
			code, segOver = append(code, p), int(p>>3)&3
		}
		code = append(code, []byte{0xF2, 0xF3}[rng.Intn(2)], op)
		x.S[CS], x.IP = 0x9000, uint16(rng.Intn(0x10000))
		for k, b := range code {
			x.Mem[Linear(x.S[CS], x.IP+uint16(k))] = b
		}
		for r := range x.R {
			x.R[r] = uint16(rng.Intn(0x10000))
		}
		x.R[CX] = uint16(rng.Intn(600))
		x.S[DS], x.S[ES], x.S[SS] = uint16(rng.Intn(0x10000)), uint16(rng.Intn(0x10000)), uint16(rng.Intn(0x10000))
		switch rng.Intn(4) {
		case 0: // overlapping, either way round
			x.S[ES] = x.S[DS]
			x.R[DI] = x.R[SI] + uint16(rng.Intn(5)) - 2
		case 1: // wrapping within the segment
			x.R[SI], x.R[DI] = 0xFFFF-uint16(rng.Intn(8)), 0xFFFF-uint16(rng.Intn(8))
		case 2: // near the top of memory
			x.S[DS], x.S[ES] = 0xFFFF, 0xFFF0
		}
		x.Flags = 0xF002
		if rng.Intn(2) == 0 {
			x.Flags |= FlagDF
		}
		y.R, y.S, y.Flags = x.R, x.S, x.Flags
		copy(y.Mem[:], x.Mem[:])
		if err := x.Step(); err != nil {
			t.Fatal(err)
		}
		y.IP = x.IP
		refRepMove(y, op, segOver)
		if x.R != y.R || !bytes.Equal(x.Mem[:], y.Mem[:]) {
			t.Fatalf("case %d % X: registers %04X, want %04X; memory same: %v", i, code, x.R, y.R, bytes.Equal(x.Mem[:], y.Mem[:]))
		}
	}
}
