package cpu

import "testing"

// run386 executes code (hand-assembled bytes) at 1000:0100 on a 386 with
// an FPU until IP passes its end. setup may initialise registers/memory.
func run386(t *testing.T, code []byte, setup func(c *CPU)) *CPU {
	t.Helper()
	c := New(nullBus{})
	c.Enable386(true)
	c.S[CS], c.S[DS], c.S[ES], c.S[SS] = 0x1000, 0x2000, 0x3000, 0x4000
	c.IP, c.R[SP] = 0x100, 0xFFFE
	copy(c.Mem[Linear(0x1000, 0x100):], code)
	if setup != nil {
		setup(c)
	}
	end := uint16(0x100 + len(code))
	for steps := 0; c.IP < end && c.S[CS] == 0x1000; steps++ {
		if steps > 1000 {
			t.Fatal("runaway")
		}
		if err := c.Step(); err != nil {
			t.Fatal(err)
		}
	}
	return c
}

func TestCPU386Instructions(t *testing.T) {
	tests := []struct {
		name  string
		code  []byte
		setup func(c *CPU)
		check func(c *CPU) bool
	}{
		{"mov eax,imm32; add eax,imm32 carries", []byte{0x66, 0xB8, 0xFF, 0xFF, 0xFF, 0xFF, 0x66, 0x05, 0x02, 0, 0, 0}, nil,
			func(c *CPU) bool { return c.Reg32(AX) == 1 && c.flag(FlagCF) }},
		{"16-bit op keeps EAX high half", []byte{0x66, 0xB8, 0x78, 0x56, 0x34, 0x12, 0xB8, 0xCD, 0xAB}, nil,
			func(c *CPU) bool { return c.Reg32(AX) == 0x1234ABCD }},
		{"movzx/movsx", []byte{0x66, 0x0F, 0xB6, 0xC3, 0x66, 0x0F, 0xBF, 0xCA}, // movzx eax,bl; movsx ecx,dx
			func(c *CPU) { c.R[BX] = 0x80F0; c.R[DX] = 0x8001 },
			func(c *CPU) bool { return c.Reg32(AX) == 0xF0 && c.Reg32(CX) == 0xFFFF8001 }},
		{"shld 16-bit count>16 rotates the source", []byte{0x0F, 0xA4, 0xD0, 20}, // shld ax,dx,20
			func(c *CPU) { c.R[AX] = 0x1234; c.R[DX] = 0xAF8A },
			func(c *CPU) bool { return c.R[AX] == 0xF8AA }},
		{"shrd eax,edx,16", []byte{0x66, 0x0F, 0xAC, 0xD0, 16},
			func(c *CPU) { c.SetReg32(AX, 0x11112222); c.SetReg32(DX, 0x33334444) },
			func(c *CPU) bool { return c.Reg32(AX) == 0x44441111 }},
		{"imul ecx; cdq; idiv ecx", []byte{0x66, 0xF7, 0xE9, 0x66, 0x99, 0x66, 0xF7, 0xF9},
			func(c *CPU) { c.SetReg32(AX, 0xFFFFFFFE); c.SetReg32(CX, 100000) }, // -2*100000/100000
			func(c *CPU) bool { return c.Reg32(AX) == 0xFFFFFFFE && c.Reg32(DX) == 0 }},
		{"32-bit addressing with SIB", []byte{0x67, 0x8B, 0x04, 0x8B}, // mov ax,[ebx+ecx*4]
			func(c *CPU) { c.SetReg32(BX, 0x10); c.SetReg32(CX, 3); c.Write16(0x2000, 0x1C, 0xBEEF) },
			func(c *CPU) bool { return c.R[AX] == 0xBEEF }},
		{"FS override and push/pop fs", []byte{0x0F, 0xA0, 0x0F, 0xA1, 0x64, 0xA1, 0x04, 0x00}, // push fs; pop fs; mov ax,fs:[4]
			func(c *CPU) { c.S[FS] = 0x5000; c.Write16(0x5000, 4, 0x4242) },
			func(c *CPU) bool { return c.R[AX] == 0x4242 && c.S[FS] == 0x5000 }},
		{"setcc and jcc rel16", []byte{0x39, 0xC0, 0x0F, 0x94, 0xC3, 0x0F, 0x84, 0x02, 0x00, 0xB3, 0x07}, // cmp ax,ax; sete bl; je +2; (mov bl,7)
			nil, func(c *CPU) bool { return c.reg8(BX) == 1 }},
		{"bt/bts/bsf/bsr", []byte{0x0F, 0xAB, 0xC8, 0x0F, 0xBC, 0xD0, 0x0F, 0xBD, 0xF0, 0x0F, 0xA3, 0xC8}, // bts ax,cx; bsf dx,ax; bsr si,ax; bt ax,cx
			func(c *CPU) { c.R[AX] = 0x0100; c.R[CX] = 3 },
			func(c *CPU) bool { return c.R[AX] == 0x0108 && c.R[DX] == 3 && c.R[SI] == 8 && c.flag(FlagCF) }},
		{"pushad/popad", []byte{0x66, 0x60, 0x66, 0x31, 0xC0, 0x66, 0x61},
			func(c *CPU) { c.SetReg32(AX, 0xCAFEF00D) },
			func(c *CPU) bool { return c.Reg32(AX) == 0xCAFEF00D && c.R[SP] == 0xFFFE }},
		{"lfs", []byte{0x0F, 0xB4, 0x1E, 0x10, 0x00}, // lfs bx,[0010]
			func(c *CPU) { c.Write16(0x2000, 0x10, 0x1234); c.Write16(0x2000, 0x12, 0x6000) },
			func(c *CPU) bool { return c.R[BX] == 0x1234 && c.S[FS] == 0x6000 }},
		{"rep movsd", []byte{0x66, 0xF3, 0xA5},
			func(c *CPU) { c.R[CX] = 2; c.Write16(0x2000, 0, 1); c.Write16(0x2000, 6, 0x0707) },
			func(c *CPU) bool { return c.Read16(0x3000, 0) == 1 && c.Read16(0x3000, 6) == 0x0707 && c.R[DI] == 8 }},
		{"pushf shows 386 flags (TP Test8086 check)", []byte{0x9C, 0x58, 0x0D, 0x00, 0xF0, 0x50, 0x9D, 0x9C, 0x5B}, // pushf; pop ax; or ax,F000; push ax; popf; pushf; pop bx
			nil, func(c *CPU) bool { return c.R[BX]&0xF000 == 0x7000 }}, // 8086: F000, 286: 0000
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if c := run386(t, tc.code, tc.setup); !tc.check(c) {
				t.Errorf("EAX=%08X EBX=%08X ECX=%08X EDX=%08X ESI=%08X flags=%04X",
					c.Reg32(AX), c.Reg32(BX), c.Reg32(CX), c.Reg32(DX), c.Reg32(SI), c.Flags)
			}
		})
	}
}

func TestModel186IgnoresPrefixes386(t *testing.T) {
	c := New(nullBus{})
	c.Mem[0] = 0x66
	if err := c.Step(); err == nil {
		t.Fatal("0x66 should not be a prefix on the 80186 model")
	}
}

// Turbo Pascal's Test8086 takes a CPU that pushes SP as it was for a 286
// or later; the 80186 model must push it decremented, or TP programs
// take it for a 386 and run 32-bit code.
func TestPushSPByModel(t *testing.T) {
	code := []byte{0x54, 0x5B} // push sp; pop bx
	for _, is386 := range []bool{false, true} {
		c := New(nullBus{})
		if is386 {
			c.Enable386(false)
		}
		c.S[CS], c.S[SS] = 0x1000, 0x4000
		c.IP, c.R[SP] = 0x100, 0xFFFE
		copy(c.Mem[Linear(0x1000, 0x100):], code)
		for range 2 {
			if err := c.Step(); err != nil {
				t.Fatal(err)
			}
		}
		want := uint16(0xFFFC)
		if is386 {
			want = 0xFFFE
		}
		if c.R[BX] != want {
			t.Errorf("386=%v: push sp pushed %04X, want %04X", is386, c.R[BX], want)
		}
	}
}
