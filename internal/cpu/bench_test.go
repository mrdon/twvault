package cpu

import "testing"

// benchLoop is a small loop with memory operands (add ax,[bx];
// mov [bx+4],ax; dec cx; jmp): the interpreter's per-instruction cost.
func benchLoop() *CPU {
	c := New(nullBus{})
	copy(c.Mem[0x1000:], []byte{0x03, 0x07, 0x89, 0x47, 0x04, 0x49, 0xEB, 0xF8})
	c.S[CS], c.IP, c.R[BX] = 0x100, 0, 0x2000
	return c
}

// BenchmarkStep times one instruction executed by Step.
func BenchmarkStep(b *testing.B) {
	c := benchLoop()
	b.ReportAllocs()
	for b.Loop() {
		if err := c.Step(); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkRun times one instruction executed by Run in batches, as a
// host's run loop does.
func BenchmarkRun(b *testing.B) {
	c := benchLoop()
	b.ReportAllocs()
	for i := 0; i < b.N; {
		n, err := c.Run(min(4096, b.N-i))
		if err != nil {
			b.Fatal(err)
		}
		i += n
	}
}
