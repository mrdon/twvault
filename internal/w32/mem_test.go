package w32

import "testing"

// A write over decoded code must take effect the next time it runs, by
// whichever path writes it: the guest (W32), or the host (WriteBytes, as
// ReadFile into code does).
func TestCodeWritesDropDecodes(t *testing.T) {
	for _, tc := range []struct {
		name  string
		write func(c *CPU, a uint32, b []byte)
	}{
		{"W32", func(c *CPU, a uint32, b []byte) {
			c.W32(a, uint32(b[0])|uint32(b[1])<<8|uint32(b[2])<<16|uint32(b[3])<<24)
		}},
		{"WriteBytes", func(c *CPU, a uint32, b []byte) { c.WriteBytes(a, b) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := NewCPU()
			c.Map(0x1000, 0x3000)
			c.R[ESP] = 0x3ff0
			// mov eax, imm32 at the start; the imm32 is rewritten below.
			c.WriteBytes(0x1000, []byte{0xb8, 1, 0, 0, 0})
			c.EIP = 0x1000
			if err := c.Run(0x1005, 10); err != nil || c.R[EAX] != 1 {
				t.Fatalf("first run: eax=%d err=%v", c.R[EAX], err)
			}
			tc.write(c, 0x1001, []byte{2, 0, 0, 0})
			c.EIP = 0x1000
			if err := c.Run(0x1005, 10); err != nil || c.R[EAX] != 2 {
				t.Fatalf("after rewrite: eax=%d (stale decode), err=%v", c.R[EAX], err)
			}
		})
	}
}

// An instruction that runs into the next page is dropped by a write to
// that page too.
func TestCodeWriteOnNextPageDropsDecode(t *testing.T) {
	c := NewCPU()
	c.Map(0x1000, 0x3000)
	c.R[ESP] = 0x3ff0
	start := uint32(0x1ffe) // mov eax, imm32 straddles 0x2000
	c.WriteBytes(start, []byte{0xb8, 1, 0, 0, 0})
	c.EIP = start
	if err := c.Run(start+5, 10); err != nil || c.R[EAX] != 1 {
		t.Fatalf("first run: eax=%d err=%v", c.R[EAX], err)
	}
	c.W8(0x2001, 7) // the immediate's third byte, on the next page
	c.EIP = start
	if err := c.Run(start+5, 10); err != nil || c.R[EAX] != 0x70001 {
		t.Fatalf("after rewrite: eax=%#x (stale decode), err=%v", c.R[EAX], err)
	}
}

// Wide accesses that straddle a page boundary still work byte by byte.
func TestStraddlingAccess(t *testing.T) {
	c := NewCPU()
	c.Map(0x1000, 0x2000)
	c.W32(0x1ffe, 0x44332211)
	if got := c.R32(0x1ffe); got != 0x44332211 {
		t.Fatalf("R32 = %#x", got)
	}
	if got := c.R16(0x1fff); got != 0x3322 {
		t.Fatalf("R16 = %#x", got)
	}
	if got := string(c.ReadBytes(0x1ffe, 4)); got != "\x11\x22\x33\x44" {
		t.Fatalf("ReadBytes = % x", got)
	}
	c.WriteBytes(0x1ffc, []byte("ab\x00\x00cd\x00"))
	if got := c.CString(0x2000); got != "cd" {
		t.Fatalf("CString = %q", got)
	}
	c.WriteBytes(0x1ffe, []byte("xyzw"))
	if got := c.CString(0x1ffe); got != "xyzw" {
		t.Fatalf("CString across pages = %q", got)
	}
}
