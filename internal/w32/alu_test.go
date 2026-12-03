package w32

import (
	"strings"
	"testing"
)

// The Win32 interpreter does its arithmetic with internal/alu; these pin
// the cases its own copy used to get wrong.

func TestSHLD16(t *testing.T) {
	// shld ax, dx, 4: 16-bit, so bits come in from DX's top, not EDX's.
	c := run(t, []byte{0x66, 0x0f, 0xa4, 0xd0, 0x04}, func(c *CPU) {
		c.R[EAX], c.R[EDX] = 0xAAAA1234, 0x5555ABCD
	})
	if c.R[EAX] != 0xAAAA234A {
		t.Fatalf("eax = %#x, want 0xaaaa234a", c.R[EAX])
	}
}

func TestRotateSetsOF(t *testing.T) {
	// rol al, 1 of 0x40: the top bit changes, so OF is set.
	c := run(t, []byte{0xd0, 0xc0}, func(c *CPU) { c.R[EAX] = 0x40 })
	if c.R[EAX]&0xFF != 0x80 || !c.OF || c.CF {
		t.Fatalf("al=%#x OF=%v CF=%v", c.R[EAX]&0xFF, c.OF, c.CF)
	}
}

func TestIDIVOverflowStops(t *testing.T) {
	c := NewCPU()
	c.Map(0x1000, 0x3000)
	c.WriteBytes(0x1000, []byte{0xf7, 0xf9}) // idiv ecx
	c.R[ESP], c.EIP = 0x3ff0, 0x1000
	c.R[EDX], c.R[EAX], c.R[ECX] = 0x80000000, 0, 1 // quotient needs 64 bits
	err := c.Run(0x1002, 10)
	if err == nil || !strings.Contains(err.Error(), "divide error") {
		t.Fatalf("err = %v, want a divide error (not a truncated quotient)", err)
	}
}
