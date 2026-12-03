package cpu

import "testing"

// BenchmarkStep times one instruction of a small loop with memory operands
// (add ax,[bx]; mov [bx+4],ax; dec cx; jmp): the interpreter's per-step cost.
func BenchmarkStep(b *testing.B) {
	c := New(nullBus{})
	copy(c.Mem[0x1000:], []byte{0x03, 0x07, 0x89, 0x47, 0x04, 0x49, 0xEB, 0xF8})
	c.S[CS], c.IP, c.R[BX] = 0x100, 0, 0x2000
	b.ReportAllocs()
	for b.Loop() {
		if err := c.Step(); err != nil {
			b.Fatal(err)
		}
	}
}
