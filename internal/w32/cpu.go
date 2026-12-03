// Package w32 is an experimental flat 32-bit x86 interpreter and Win32
// loader for the TWGS-era TradeWars 2002 (Delphi 4 programs). Spike quality.
package w32

import (
	"fmt"

	"github.com/mrdon/twvault/internal/alu"
	"github.com/mrdon/twvault/internal/x87"
	"golang.org/x/arch/x86/x86asm"
)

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
	FPU                        *x87.FPU // created on first use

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

	// sinceYield counts toward YieldEvery (cheaper than Steps%YieldEvery).
	sinceYield uint64
	// lastCode is the decode table of the page this thread last ran in.
	lastCode   *codeTable
	lastCodePg uint32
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

// Thread returns a CPU with fresh registers sharing c's memory and hooks.
func (c *CPU) Thread() *CPU {
	return &CPU{mem: c.mem, HookLo: c.HookLo, HookHi: c.HookHi, Hook: c.Hook, Yield: c.Yield, YieldEvery: c.YieldEvery, Trace: c.Trace,
		Watch: c.Watch, WatchLo: c.WatchLo, WatchHi: c.WatchHi}
}

func (c *CPU) Push(v uint32) { c.R[ESP] -= 4; c.W32(c.R[ESP], v) }
func (c *CPU) Pop() uint32   { v := c.R32(c.R[ESP]); c.R[ESP] += 4; return v }

// Arg returns stdcall argument i (0-based) when ESP points at the return address.
func (c *CPU) Arg(i int) uint32 { return c.R32(c.R[ESP] + 4 + uint32(4*i)) }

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
		if c.sinceYield++; c.Yield != nil && c.sinceYield >= c.YieldEvery {
			c.sinceYield = 0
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

// The arithmetic is internal/alu's (shared with the real-mode
// interpreter); status and setStatus move its flags word in and out of
// this CPU's flag fields.

func (c *CPU) status() uint16 {
	var f uint16
	if c.CF {
		f |= alu.CF
	}
	if c.PF {
		f |= alu.PF
	}
	if c.AF {
		f |= alu.AF
	}
	if c.ZF {
		f |= alu.ZF
	}
	if c.SF {
		f |= alu.SF
	}
	if c.OF {
		f |= alu.OF
	}
	return f
}

func (c *CPU) setStatus(f uint16) {
	c.CF, c.PF, c.AF = f&alu.CF != 0, f&alu.PF != 0, f&alu.AF != 0
	c.ZF, c.SF, c.OF = f&alu.ZF != 0, f&alu.SF != 0, f&alu.OF != 0
}

func (c *CPU) add(a, b, carry uint32, sz int) uint32 {
	r, f := alu.Add(a, b, carry != 0, sz, 0)
	c.setStatus(f)
	return r
}

func (c *CPU) sub(a, b, borrow uint32, sz int) uint32 {
	r, f := alu.Sub(a, b, borrow != 0, sz, 0)
	c.setStatus(f)
	return r
}

func (c *CPU) logic(r uint32, sz int) uint32 {
	r, f := alu.Logic(r, sz, 0)
	c.setStatus(f)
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
