package w32

import "testing"

// BenchmarkStep times the same loop as internal/cpu's BenchmarkStep, in
// 32-bit code (add eax,[ebx]; mov [ebx+4],eax; dec ecx; jmp).
func BenchmarkStep(b *testing.B) {
	c := NewCPU()
	c.Map(0x1000, 0x3000)
	c.WriteBytes(0x1000, []byte{0x03, 0x03, 0x89, 0x43, 0x04, 0x49, 0xEB, 0xF8})
	c.R[ESP], c.R[EBX], c.EIP = 0x3ff0, 0x2000, 0x1000
	c.Yield, c.YieldEvery = func() {}, 20000
	b.ReportAllocs()
	b.ResetTimer()
	if err := c.Run(0xFFFFFFFF, uint64(b.N)); err != nil && err.Error() != "step limit" {
		b.Fatal(err)
	}
}
