package w32

import "testing"

// run executes code at 0x1000 (data page at 0x2000, stack at 0x3000) and
// returns the CPU when it reaches the end of the code.
func run(t *testing.T, code []byte, setup func(c *CPU)) *CPU {
	t.Helper()
	c := NewCPU()
	c.Map(0x1000, 0x3000)
	c.WriteBytes(0x1000, code)
	c.R[ESP] = 0x3ff0
	c.EIP = 0x1000
	if setup != nil {
		setup(c)
	}
	if err := c.Run(0x1000+uint32(len(code)), 1000); err != nil {
		t.Fatal(err)
	}
	return c
}

// BT with a memory operand and a register offset addresses a bit string:
// bit 0x54 is bit 4 of the byte at +10, not bit 20 of the first dword.
// (Delphi's character sets; getting this wrong made TW2002 ignore typing.)
func TestBTMemoryBitString(t *testing.T) {
	code := []byte{0x0f, 0xa3, 0x03} // bt [ebx], eax
	c := run(t, code, func(c *CPU) {
		c.R[EBX], c.R[EAX] = 0x2000, 0x54
		c.W8(0x2000+10, 1<<4)
	})
	if !c.CF {
		t.Fatal("bit 0x54 of the string not found")
	}
	c = run(t, code, func(c *CPU) {
		c.R[EBX], c.R[EAX] = 0x2000, 0x54
		c.W32(0x2000, 1<<20) // the wrong place
	})
	if c.CF {
		t.Fatal("BT wrapped the offset inside the first dword")
	}
}

// FILD/FISTP qword must copy any 64-bit value exactly: Delphi copies memory
// 8 bytes at a time through the FPU. A float64 register would round.
func TestFPUQwordCopyIsExact(t *testing.T) {
	code := []byte{
		0xdf, 0x2b, // fild qword [ebx]
		0xdf, 0x7b, 0x08, // fistp qword [ebx+8]
	}
	var v uint64 = 0x6f57205d6d34345b // "[44m]Wo": not a float64-exact integer
	c := run(t, code, func(c *CPU) {
		c.R[EBX] = 0x2000
		c.W32(0x2000, uint32(v))
		c.W32(0x2004, uint32(v>>32))
	})
	got := uint64(c.R32(0x2008)) | uint64(c.R32(0x200c))<<32
	if got != v {
		t.Fatalf("copied %#x, want %#x", got, v)
	}
}

// FBSTP stores packed BCD (Delphi's float-to-text).
func TestFBSTP(t *testing.T) {
	code := []byte{
		0xdb, 0x03, // fild dword [ebx]
		0xdf, 0x73, 0x10, // fbstp [ebx+0x10]
	}
	c := run(t, code, func(c *CPU) {
		c.R[EBX] = 0x2000
		c.W32(0x2000, 1234567)
	})
	want := []byte{0x67, 0x45, 0x23, 0x01, 0, 0, 0, 0, 0, 0}
	got := c.ReadBytes(0x2010, 10)
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("BCD % x, want % x", got, want)
		}
	}
}

// [esp+disp] has a SIB byte with no index register.
func TestESPRelativeAddress(t *testing.T) {
	code := []byte{0x8d, 0x44, 0x24, 0x04} // lea eax, [esp+4]
	c := run(t, code, nil)
	if c.R[EAX] != 0x3ff4 {
		t.Fatalf("lea eax,[esp+4] = %#x", c.R[EAX])
	}
}
