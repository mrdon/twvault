// Package w32 is an experimental flat 32-bit x86 interpreter and Win32
// loader for the TWGS-era TradeWars 2002 (Delphi 4 programs). Spike quality.
package w32

import (
	"fmt"
	"math/bits"

	"golang.org/x/arch/x86/x86asm"
)

const pageBits = 12
const pageSize = 1 << pageBits

// Stop ends a Run with a reason (unimplemented feature, exit, ...).
type Stop struct {
	Reason string
	// Exited is set when the program ended itself (ExitProcess) with Code.
	Exited bool
	Code   uint32
}

func (s *Stop) Error() string { return s.Reason }

func stopf(f string, a ...any) { panic(&Stop{Reason: fmt.Sprintf(f, a...)}) }

// CPU is a flat-model 32-bit x86 with sparse memory.
type CPU struct {
	R                          [8]uint32 // EAX ECX EDX EBX ESP EBP ESI EDI
	EIP                        uint32
	CF, PF, AF, ZF, SF, OF, DF bool
	IDF                        bool // EFLAGS.ID: toggleable, so CPUID is available
	FSBase                     uint32
	FPUCW                      uint16 // x87 control word
	FPU                        *fpu

	*mem // shared by all threads of a process
	// Yield, if set, is called every YieldEvery instructions (thread switch).
	Yield func()
	// calls is the depth of nested host-to-guest calls on this thread.
	calls int
	// Watch, if set, sees every byte written to [WatchLo, WatchHi).
	Watch            func(c *CPU, addr uint32, v byte)
	WatchLo, WatchHi uint32
	// Trace, if set, sees every instruction before it executes.
	Trace      func(c *CPU, in *x86asm.Inst)
	YieldEvery uint64

	// Hook is called when EIP enters [HookLo, HookHi); it emulates the call.
	HookLo, HookHi uint32
	Hook           func(c *CPU, addr uint32)

	Steps   uint64
	LastEIP uint32
}

const (
	EAX = iota
	ECX
	EDX
	EBX
	ESP
	EBP
	ESI
	EDI
)

// RetBase..RetBase+4*maxCallDepth are the return addresses of active
// host-to-guest calls (one per nesting level of CallGuest on a thread).
const (
	RetBase      = thunkBase + 0x80000
	maxCallDepth = 4096
)

// HostUnwind is panicked when guest code returns to an outer CallGuest
// frame, skipping inner ones; that CallGuest recovers it.
type HostUnwind struct{ Addr uint32 }

type mem struct {
	pages    [1 << (32 - pageBits)]*[pageSize]byte
	codePage [1 << (32 - pageBits)]bool
	cache    map[uint32]*x86asm.Inst
}

func NewCPU() *CPU { return &CPU{mem: &mem{cache: map[uint32]*x86asm.Inst{}}} }

// Thread returns a CPU with fresh registers sharing c's memory and hooks.
func (c *CPU) Thread() *CPU {
	return &CPU{mem: c.mem, HookLo: c.HookLo, HookHi: c.HookHi, Hook: c.Hook, Yield: c.Yield, YieldEvery: c.YieldEvery, Trace: c.Trace,
		Watch: c.Watch, WatchLo: c.WatchLo, WatchHi: c.WatchHi}
}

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

func (c *CPU) R8(a uint32) byte { return c.page(a)[a&(pageSize-1)] }
func (c *CPU) W8(a uint32, v byte) {
	if c.Watch != nil && a >= c.WatchLo && a < c.WatchHi {
		c.Watch(c, a, v)
	}
	c.page(a)[a&(pageSize-1)] = v
	c.invalidate(a)
}
func (c *CPU) R16(a uint32) uint16    { return uint16(c.R8(a)) | uint16(c.R8(a+1))<<8 }
func (c *CPU) R32(a uint32) uint32    { return uint32(c.R16(a)) | uint32(c.R16(a+2))<<16 }
func (c *CPU) W16(a uint32, v uint16) { c.W8(a, byte(v)); c.W8(a+1, byte(v>>8)) }
func (c *CPU) W32(a uint32, v uint32) { c.W16(a, uint16(v)); c.W16(a+2, uint16(v>>16)) }

// invalidate drops cached decodes near a written byte (self-modifying code
// and thunk patching). Cheap enough: only code pages are cached.
func (c *CPU) invalidate(a uint32) {
	if !c.codePage[a>>pageBits] {
		return
	}
	for i := uint32(0); i < 16; i++ {
		delete(c.cache, a-i)
	}
}

func (c *CPU) WriteBytes(a uint32, b []byte) {
	if c.Watch != nil && a < c.WatchHi && a+uint32(len(b)) > c.WatchLo {
		for i, v := range b {
			if x := a + uint32(i); x >= c.WatchLo && x < c.WatchHi {
				c.Watch(c, x, v)
			}
		}
	}
	for i, v := range b {
		c.page(a + uint32(i))[(a+uint32(i))&(pageSize-1)] = v
	}
}

func (c *CPU) ReadBytes(a uint32, n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = c.R8(a + uint32(i))
	}
	return b
}

// CString reads a NUL-terminated string (max 4096).
func (c *CPU) CString(a uint32) string {
	if a == 0 {
		return ""
	}
	var b []byte
	for i := 0; i < 4096; i++ {
		v := c.R8(a + uint32(i))
		if v == 0 {
			break
		}
		b = append(b, v)
	}
	return string(b)
}

func (c *CPU) Push(v uint32) { c.R[ESP] -= 4; c.W32(c.R[ESP], v) }
func (c *CPU) Pop() uint32   { v := c.R32(c.R[ESP]); c.R[ESP] += 4; return v }

// Arg returns stdcall argument i (0-based) when ESP points at the return address.
func (c *CPU) Arg(i int) uint32 { return c.R32(c.R[ESP] + 4 + uint32(4*i)) }

func (c *CPU) fetch(eip uint32) *x86asm.Inst {
	if in, ok := c.cache[eip]; ok {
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
	c.cache[eip] = &in
	c.codePage[eip>>pageBits] = true
	return &in
}

// Run executes until EIP == until, or a Stop panic (returned as error).
func (c *CPU) Run(until uint32, maxSteps uint64) (err error) {
	defer func() {
		if r := recover(); r != nil {
			if _, ok := r.(*HostUnwind); ok {
				panic(r) // a guest longjmp: let the owning CallGuest catch it
			}
			if s, ok := r.(*Stop); ok {
				err = s
				return
			}
			err = fmt.Errorf("panic at eip %#08x: %v", c.LastEIP, r)
		}
	}()
	for c.EIP != until {
		if c.EIP >= RetBase && c.EIP < RetBase+4*maxCallDepth {
			// Guest code returned to an outer host call (it longjmp'd past
			// this one, e.g. a Delphi exception handler): unwind to it.
			panic(&HostUnwind{Addr: c.EIP})
		}
		if c.EIP >= c.HookLo && c.EIP < c.HookHi {
			c.Hook(c, c.EIP)
			continue
		}
		if maxSteps > 0 && c.Steps >= maxSteps {
			return &Stop{Reason: "step limit"}
		}
		c.Steps++
		if c.Yield != nil && c.Steps%c.YieldEvery == 0 {
			c.Yield()
		}
		c.LastEIP = c.EIP
		in := c.fetch(c.EIP)
		if c.Trace != nil {
			c.Trace(c, in)
		}
		c.EIP += uint32(in.Len)
		c.exec(in)
	}
	return nil
}

// ---- operands ----

func regInfo(r x86asm.Reg) (idx int, size int, high bool) {
	switch {
	case r >= x86asm.EAX && r <= x86asm.EDI:
		return int(r - x86asm.EAX), 4, false
	case r >= x86asm.AX && r <= x86asm.DI:
		return int(r - x86asm.AX), 2, false
	case r >= x86asm.AL && r <= x86asm.BL:
		return int(r - x86asm.AL), 1, false
	case r >= x86asm.AH && r <= x86asm.BH:
		return int(r - x86asm.AH), 1, true
	}
	stopf("unsupported register %v", r)
	return
}

func (c *CPU) getReg(r x86asm.Reg) uint32 {
	i, sz, hi := regInfo(r)
	switch {
	case sz == 4:
		return c.R[i]
	case sz == 2:
		return c.R[i] & 0xFFFF
	case hi:
		return c.R[i] >> 8 & 0xFF
	}
	return c.R[i] & 0xFF
}

func (c *CPU) setReg(r x86asm.Reg, v uint32) {
	i, sz, hi := regInfo(r)
	switch {
	case sz == 4:
		c.R[i] = v
	case sz == 2:
		c.R[i] = c.R[i]&0xFFFF0000 | v&0xFFFF
	case hi:
		c.R[i] = c.R[i]&0xFFFF00FF | (v&0xFF)<<8
	default:
		c.R[i] = c.R[i]&0xFFFFFF00 | v&0xFF
	}
}

func (c *CPU) ea(m x86asm.Mem) uint32 {
	a := uint32(m.Disp)
	if m.Base != 0 {
		a += c.getReg(m.Base)
	}
	if m.Index != 0 {
		a += c.getReg(m.Index) * uint32(m.Scale)
	}
	if m.Segment == x86asm.FS {
		a += c.FSBase
	}
	return a
}

func argSize(in *x86asm.Inst, a x86asm.Arg) int {
	switch v := a.(type) {
	case x86asm.Reg:
		_, sz, _ := regInfo(v)
		return sz
	case x86asm.Mem:
		return in.MemBytes
	}
	return in.DataSize / 8
}

func (c *CPU) load(in *x86asm.Inst, a x86asm.Arg, sz int) uint32 {
	switch v := a.(type) {
	case x86asm.Reg:
		return c.getReg(v)
	case x86asm.Mem:
		ad := c.ea(v)
		switch sz {
		case 1:
			return uint32(c.R8(ad))
		case 2:
			return uint32(c.R16(ad))
		}
		return c.R32(ad)
	case x86asm.Imm:
		return uint32(v) & mask(sz)
	case x86asm.Rel:
		return c.EIP + uint32(v)
	}
	stopf("bad operand %v in %v", a, in)
	return 0
}

func (c *CPU) store(in *x86asm.Inst, a x86asm.Arg, sz int, v uint32) {
	switch t := a.(type) {
	case x86asm.Reg:
		c.setReg(t, v)
	case x86asm.Mem:
		ad := c.ea(t)
		switch sz {
		case 1:
			c.W8(ad, byte(v))
		case 2:
			c.W16(ad, uint16(v))
		default:
			c.W32(ad, v)
		}
	default:
		stopf("bad destination %v in %v", a, in)
	}
}

func mask(sz int) uint32 {
	if sz == 4 {
		return 0xFFFFFFFF
	}
	return 1<<(8*sz) - 1
}

func signBit(sz int) uint32 { return 1 << (8*sz - 1) }

func sext(v uint32, sz int) uint32 {
	switch sz {
	case 1:
		return uint32(int32(int8(v)))
	case 2:
		return uint32(int32(int16(v)))
	}
	return v
}

// ---- flags ----

func (c *CPU) szp(r uint32, sz int) {
	r &= mask(sz)
	c.ZF = r == 0
	c.SF = r&signBit(sz) != 0
	c.PF = bits.OnesCount8(uint8(r))%2 == 0
}

func (c *CPU) add(a, b, carry uint32, sz int) uint32 {
	m := mask(sz)
	r64 := uint64(a&m) + uint64(b&m) + uint64(carry)
	r := uint32(r64) & m
	c.CF = r64>>(8*sz) != 0
	c.OF = (a^r)&(b^r)&signBit(sz) != 0
	c.AF = (a^b^r)&0x10 != 0
	c.szp(r, sz)
	return r
}

func (c *CPU) sub(a, b, borrow uint32, sz int) uint32 {
	m := mask(sz)
	r := (a - b - borrow) & m
	c.CF = uint64(a&m) < uint64(b&m)+uint64(borrow)
	c.OF = (a^b)&(a^r)&signBit(sz) != 0
	c.AF = (a^b^r)&0x10 != 0
	c.szp(r, sz)
	return r
}

func (c *CPU) logic(r uint32, sz int) uint32 {
	r &= mask(sz)
	c.CF, c.OF, c.AF = false, false, false
	c.szp(r, sz)
	return r
}

func (c *CPU) cond(op x86asm.Op) bool {
	switch op {
	case x86asm.JO, x86asm.SETO, x86asm.CMOVO:
		return c.OF
	case x86asm.JNO, x86asm.SETNO, x86asm.CMOVNO:
		return !c.OF
	case x86asm.JB, x86asm.SETB, x86asm.CMOVB:
		return c.CF
	case x86asm.JAE, x86asm.SETAE, x86asm.CMOVAE:
		return !c.CF
	case x86asm.JE, x86asm.SETE, x86asm.CMOVE:
		return c.ZF
	case x86asm.JNE, x86asm.SETNE, x86asm.CMOVNE:
		return !c.ZF
	case x86asm.JBE, x86asm.SETBE, x86asm.CMOVBE:
		return c.CF || c.ZF
	case x86asm.JA, x86asm.SETA, x86asm.CMOVA:
		return !c.CF && !c.ZF
	case x86asm.JS, x86asm.SETS, x86asm.CMOVS:
		return c.SF
	case x86asm.JNS, x86asm.SETNS, x86asm.CMOVNS:
		return !c.SF
	case x86asm.JP, x86asm.SETP, x86asm.CMOVP:
		return c.PF
	case x86asm.JNP, x86asm.SETNP, x86asm.CMOVNP:
		return !c.PF
	case x86asm.JL, x86asm.SETL, x86asm.CMOVL:
		return c.SF != c.OF
	case x86asm.JGE, x86asm.SETGE, x86asm.CMOVGE:
		return c.SF == c.OF
	case x86asm.JLE, x86asm.SETLE, x86asm.CMOVLE:
		return c.ZF || c.SF != c.OF
	case x86asm.JG, x86asm.SETG, x86asm.CMOVG:
		return !c.ZF && c.SF == c.OF
	}
	stopf("bad condition %v", op)
	return false
}

func (c *CPU) Flags() uint32 {
	f := uint32(0x202)
	set := func(b bool, bit uint32) {
		if b {
			f |= bit
		}
	}
	set(c.CF, 1)
	set(c.PF, 4)
	set(c.AF, 0x10)
	set(c.ZF, 0x40)
	set(c.SF, 0x80)
	set(c.DF, 0x400)
	set(c.OF, 0x800)
	set(c.IDF, 1<<21)
	return f
}

func (c *CPU) SetFlags(f uint32) {
	c.IDF = f&(1<<21) != 0
	c.CF, c.PF, c.AF = f&1 != 0, f&4 != 0, f&0x10 != 0
	c.ZF, c.SF, c.DF, c.OF = f&0x40 != 0, f&0x80 != 0, f&0x400 != 0, f&0x800 != 0
}
