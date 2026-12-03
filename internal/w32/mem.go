package w32

import (
	"encoding/binary"

	"golang.org/x/arch/x86/x86asm"
)

// Guest memory and the decoded-instruction cache, shared by all threads
// of a process.

const pageBits = 12
const pageSize = 1 << pageBits
const pageMask = pageSize - 1

// maxInstLen is the longest x86 instruction: a write can change the
// decode of any instruction starting up to maxInstLen-1 bytes before it.
const maxInstLen = 15

// codeTable holds the decodes of one page, indexed by offset.
type codeTable [pageSize]*x86asm.Inst

type mem struct {
	pages [1 << (32 - pageBits)]*[pageSize]byte
	// codePage marks pages some cached instruction was decoded from, so a
	// write elsewhere skips invalidation with one array load.
	codePage [1 << (32 - pageBits)]bool
	code     map[uint32]*codeTable
}

func NewCPU() *CPU { return &CPU{mem: &mem{code: map[uint32]*codeTable{}}} }

// Map makes [addr, addr+n) addressable (zero-filled).
func (c *CPU) Map(addr, n uint32) {
	for p := addr >> pageBits; p <= (addr+n-1)>>pageBits; p++ {
		if c.pages[p] == nil {
			c.pages[p] = new([pageSize]byte)
		}
	}
}

func (c *CPU) Mapped(addr uint32) bool { return c.pages[addr>>pageBits] != nil }

func (c *CPU) page(addr uint32) *[pageSize]byte {
	p := c.pages[addr>>pageBits]
	if p == nil {
		stopf("page fault at %#08x (eip %#08x)", addr, c.LastEIP)
	}
	return p
}

func (c *CPU) watched(a, n uint32) bool {
	return c.Watch != nil && a < c.WatchHi && a+n > c.WatchLo
}

func (c *CPU) R8(a uint32) byte { return c.page(a)[a&pageMask] }
func (c *CPU) W8(a uint32, v byte) {
	if c.Watch != nil && a >= c.WatchLo && a < c.WatchHi {
		c.Watch(c, a, v)
	}
	c.page(a)[a&pageMask] = v
	c.invalidate(a, 1)
}

// The wider accesses take one page lookup when they don't straddle a
// page (nearly always), and fall back to bytes when they do.

func (c *CPU) R16(a uint32) uint16 {
	if off := a & pageMask; off <= pageSize-2 {
		return binary.LittleEndian.Uint16(c.page(a)[off:])
	}
	return uint16(c.R8(a)) | uint16(c.R8(a+1))<<8
}

func (c *CPU) R32(a uint32) uint32 {
	if off := a & pageMask; off <= pageSize-4 {
		return binary.LittleEndian.Uint32(c.page(a)[off:])
	}
	return uint32(c.R16(a)) | uint32(c.R16(a+2))<<16
}

func (c *CPU) W16(a uint32, v uint16) {
	if off := a & pageMask; off <= pageSize-2 && !c.watched(a, 2) {
		binary.LittleEndian.PutUint16(c.page(a)[off:], v)
		c.invalidate(a, 2)
		return
	}
	c.W8(a, byte(v))
	c.W8(a+1, byte(v>>8))
}

func (c *CPU) W32(a uint32, v uint32) {
	if off := a & pageMask; off <= pageSize-4 && !c.watched(a, 4) {
		binary.LittleEndian.PutUint32(c.page(a)[off:], v)
		c.invalidate(a, 4)
		return
	}
	c.W16(a, uint16(v))
	c.W16(a+2, uint16(v>>16))
}

// invalidate drops cached decodes that overlap [a, a+n) (self-modifying
// code, thunk patching, host writes such as ReadFile into code).
func (c *CPU) invalidate(a, n uint32) {
	first, last := a>>pageBits, (a+n-1)>>pageBits
	if !c.codePage[first] && !c.codePage[last] {
		return
	}
	var t *codeTable
	pg := ^uint32(0)
	for x := a - (maxInstLen - 1); x != a+n; x++ {
		if x>>pageBits != pg {
			pg = x >> pageBits
			t = c.code[pg]
		}
		if t != nil {
			t[x&pageMask] = nil
		}
	}
}

func (c *CPU) WriteBytes(a uint32, b []byte) {
	if c.watched(a, uint32(len(b))) {
		for i, v := range b {
			if x := a + uint32(i); x >= c.WatchLo && x < c.WatchHi {
				c.Watch(c, x, v)
			}
		}
	}
	for done := 0; done < len(b); {
		x := a + uint32(done)
		done += copy(c.page(x)[x&pageMask:], b[done:])
	}
	if len(b) > 0 {
		for x, end := a, a+uint32(len(b)); ; {
			// invalidate per page, so codePage is checked for each.
			n := min(end-x, pageSize-x&pageMask)
			c.invalidate(x, n)
			if x += n; x == end {
				break
			}
		}
	}
}

func (c *CPU) ReadBytes(a uint32, n int) []byte {
	b := make([]byte, n)
	for done := 0; done < n; {
		x := a + uint32(done)
		done += copy(b[done:], c.page(x)[x&pageMask:])
	}
	return b
}

// CString reads a NUL-terminated string (max 4096).
func (c *CPU) CString(a uint32) string {
	if a == 0 {
		return ""
	}
	var b []byte
	for len(b) < 4096 {
		x := a + uint32(len(b))
		chunk := c.page(x)[x&pageMask:]
		chunk = chunk[:min(len(chunk), 4096-len(b))]
		for i, v := range chunk {
			if v == 0 {
				return string(append(b, chunk[:i]...))
			}
		}
		b = append(b, chunk...)
	}
	return string(b)
}

// fetch returns the decoded instruction at eip, decoding it on first use.
func (c *CPU) fetch(eip uint32) *x86asm.Inst {
	pg := eip >> pageBits
	t := c.lastCode
	if t == nil || pg != c.lastCodePg {
		t = c.code[pg]
		if t == nil {
			t = new(codeTable)
			c.code[pg] = t
		}
		c.lastCode, c.lastCodePg = t, pg
	}
	if in := t[eip&pageMask]; in != nil {
		return in
	}
	buf := make([]byte, 16)
	for i := range buf {
		if !c.Mapped(eip + uint32(i)) {
			buf = buf[:i]
			break
		}
		buf[i] = c.R8(eip + uint32(i))
	}
	in, err := x86asm.Decode(buf, 32)
	if err != nil {
		stopf("decode error at %#08x: %v (% x)", eip, err, buf)
	}
	t[eip&pageMask] = &in
	// An instruction may run into the next page: writes there must drop it too.
	c.codePage[pg] = true
	c.codePage[(eip+uint32(in.Len)-1)>>pageBits] = true
	return &in
}
