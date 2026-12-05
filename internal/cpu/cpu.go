// Package cpu is a real-mode x86 interpreter covering the 8086 and 80186
// instruction sets, which is what Turbo Pascal era DOS programs use, plus
// optionally the 80386 real-mode extensions and an 80387 coprocessor.
package cpu

import "fmt"

// Register indexes into CPU.R, in x86 encoding order.
const (
	AX = iota
	CX
	DX
	BX
	SP
	BP
	SI
	DI
)

// Segment register indexes into CPU.S, in x86 encoding order.
const (
	ES = iota
	CS
	SS
	DS
	FS
	GS
)

// CPU models.
const (
	// Model186 is the default: 8086 plus the 80186 additions.
	Model186 = iota
	// Model386 adds 32-bit operands/addressing, FS/GS and 0F opcodes, in
	// real mode only.
	Model386
)

// Flag bits.
const (
	FlagCF uint16 = 1 << 0
	FlagPF uint16 = 1 << 2
	FlagAF uint16 = 1 << 4
	FlagZF uint16 = 1 << 6
	FlagSF uint16 = 1 << 7
	FlagTF uint16 = 1 << 8
	FlagIF uint16 = 1 << 9
	FlagDF uint16 = 1 << 10
	FlagOF uint16 = 1 << 11
)

// MemSize covers the 1MB real-mode address space plus the HMA wrap area.
const MemSize = 0x110000

// TrapOpcode is an otherwise unused opcode (ICEBP on later CPUs). When the CPU
// executes TrapOpcode followed by an interrupt number byte, it calls Trap.
// Interrupt vectors that the host implements point at such stubs, so guest
// code can hook and chain them like real BIOS/DOS vectors.
const TrapOpcode = 0xF1

// Bus handles I/O ports and host-implemented interrupts.
type Bus interface {
	// Trap is invoked for a TrapOpcode stub with the given interrupt number.
	Trap(c *CPU, n byte)
	In(port uint16, word bool) uint16
	Out(port uint16, val uint16, word bool)
}

// CPU is the processor state plus its memory.
type CPU struct {
	R [8]uint16
	// RH holds the high halves of the 32-bit registers (386 mode).
	RH    [8]uint16
	S     [6]uint16
	IP    uint16
	Flags uint16
	// Mem is an array, not a slice, so an address masked to 20 bits
	// (Linear, lin) needs no bounds check: the interpreter's hottest path.
	Mem *[MemSize]byte
	Bus Bus
	// Model selects the instruction set; see Model186/Model386.
	Model int
	// FPU is the numeric coprocessor, or nil if none is fitted.
	FPU *FPU
	// CR0 is the 386 machine status/control register (PE is never set).
	CR0 uint32

	// Halted is set by HLT; the host decides what to do about it.
	Halted bool
	// Cycles counts executed instructions.
	Cycles uint64

	// per-instruction decode state
	segOver  int // -1 if none
	rep      byte
	opIP     uint16 // IP of current instruction start (for faults)
	opCS     uint16
	modrmMod byte
	modrmReg byte
	modrmRM  byte
	eaSeg    int
	eaOff    uint32
	opsz32   bool // 66h operand-size prefix seen
	adsz32   bool // 67h address-size prefix seen
}

// New returns a CPU with zeroed memory.
func New(bus Bus) *CPU {
	return &CPU{Mem: new([MemSize]byte), Bus: bus, Flags: 0xF002}
}

// Enable386 switches the CPU to the 80386 real-mode instruction set and,
// if fpu is set, fits an 80387.
func (c *CPU) Enable386(fpu bool) {
	c.Model = Model386
	c.Flags = c.Flags&0x0FD5 | 0x0002
	c.CR0 = 0x7FFFFFE0
	if fpu {
		c.FPU = NewFPU()
		c.CR0 |= 0x10 // ET: 387 present
	}
}

// Linear converts seg:off to a linear address with 8086 1MB wraparound.
func Linear(seg, off uint16) uint32 {
	return (uint32(seg)<<4 + uint32(off)) & 0xFFFFF
}

func (c *CPU) Read8(seg, off uint16) byte { return c.Mem[Linear(seg, off)] }
func (c *CPU) Read16(seg, off uint16) uint16 {
	return uint16(c.Mem[Linear(seg, off)]) | uint16(c.Mem[Linear(seg, off+1)])<<8
}
func (c *CPU) Write8(seg, off uint16, v byte) { c.Mem[Linear(seg, off)] = v }
func (c *CPU) Write16(seg, off uint16, v uint16) {
	c.Mem[Linear(seg, off)] = byte(v)
	c.Mem[Linear(seg, off+1)] = byte(v >> 8)
}

func (c *CPU) fetch8() byte {
	b := c.Read8(c.S[CS], c.IP)
	c.IP++
	return b
}

func (c *CPU) fetch16() uint16 {
	v := c.Read16(c.S[CS], c.IP)
	c.IP += 2
	return v
}

func (c *CPU) fetch32() uint32 {
	lo := c.fetch16()
	return uint32(lo) | uint32(c.fetch16())<<16
}

// 8-bit register access: AL CL DL BL AH CH DH BH.
func (c *CPU) reg8(i byte) byte {
	if i < 4 {
		return byte(c.R[i])
	}
	return byte(c.R[i-4] >> 8)
}

func (c *CPU) setReg8(i byte, v byte) {
	if i < 4 {
		c.R[i] = c.R[i]&0xFF00 | uint16(v)
	} else {
		c.R[i-4] = c.R[i-4]&0x00FF | uint16(v)<<8
	}
}

// AL and friends for the host.
func (c *CPU) AL() byte          { return byte(c.R[AX]) }
func (c *CPU) AH() byte          { return byte(c.R[AX] >> 8) }
func (c *CPU) SetAL(v byte)      { c.setReg8(0, v) }
func (c *CPU) SetAH(v byte)      { c.setReg8(4, v) }
func (c *CPU) Reg8(i byte) byte  { return c.reg8(i) }
func (c *CPU) SetReg8(i, v byte) { c.setReg8(i, v) }

func (c *CPU) flag(f uint16) bool { return c.Flags&f != 0 }

func (c *CPU) setFlag(f uint16, on bool) {
	if on {
		c.Flags |= f
	} else {
		c.Flags &^= f
	}
}

// SetCF sets or clears the carry flag (used by host services for errors).
func (c *CPU) SetCF(on bool) { c.setFlag(FlagCF, on) }
func (c *CPU) SetZF(on bool) { c.setFlag(FlagZF, on) }

// Push pushes a word on the guest stack.
func (c *CPU) Push(v uint16) {
	c.R[SP] -= 2
	c.Write16(c.S[SS], c.R[SP], v)
}

// Pop pops a word from the guest stack.
func (c *CPU) Pop() uint16 {
	v := c.Read16(c.S[SS], c.R[SP])
	c.R[SP] += 2
	return v
}

// Interrupt performs a real-mode interrupt through the IVT.
func (c *CPU) Interrupt(n byte) {
	c.Push(c.Flags)
	c.Push(c.S[CS])
	c.Push(c.IP)
	c.setFlag(FlagIF, false)
	c.setFlag(FlagTF, false)
	c.IP = c.Read16(0, uint16(n)*4)
	c.S[CS] = c.Read16(0, uint16(n)*4+2)
}

// Fault is returned by Step for conditions the guest can't recover from.
type Fault struct {
	CS, IP uint16
	Msg    string
}

func (f *Fault) Error() string { return fmt.Sprintf("cpu fault at %04X:%04X: %s", f.CS, f.IP, f.Msg) }

func (c *CPU) fault(format string, args ...any) *Fault {
	return &Fault{CS: c.opCS, IP: c.opIP, Msg: fmt.Sprintf(format, args...)}
}

// Step executes one instruction (including its prefixes). If the trap
// flag was set when the instruction started, a single-step interrupt
// (INT 1) follows it, as on the 8086.
func (c *CPU) Step() error {
	trap := c.Flags&FlagTF != 0
	err := c.step()
	if trap && err == nil {
		c.Interrupt(1)
	}
	return err
}

func (c *CPU) step() (err error) {
	c.opCS, c.opIP = c.S[CS], c.IP
	c.segOver = -1
	c.rep = 0
	c.opsz32, c.adsz32 = false, false
	c.Cycles++
	for {
		op := c.fetch8()
		switch op {
		case 0x26, 0x2E, 0x36, 0x3E:
			c.segOver = int(op>>3) & 3
			continue
		case 0xF0: // LOCK
			continue
		case 0xF2, 0xF3:
			c.rep = op
			continue
		case 0x64, 0x65, 0x66, 0x67:
			if c.Model < Model386 {
				return c.exec(op)
			}
			switch op {
			case 0x66:
				c.opsz32 = true
			case 0x67:
				c.adsz32 = true
			default:
				c.segOver = int(op-0x64) + FS
			}
			continue
		}
		return c.exec(op)
	}
}

// pushv pushes a value of sz (2 or 4) bytes.
func (c *CPU) pushv(sz int, v uint32) {
	if sz == 4 {
		c.R[SP] -= 4
		c.Write16(c.S[SS], c.R[SP], uint16(v))
		c.Write16(c.S[SS], c.R[SP]+2, uint16(v>>16))
		return
	}
	c.Push(uint16(v))
}

func (c *CPU) popv(sz int) uint32 {
	if sz == 4 {
		lo := c.Read16(c.S[SS], c.R[SP])
		hi := c.Read16(c.S[SS], c.R[SP]+2)
		c.R[SP] += 4
		return uint32(lo) | uint32(hi)<<16
	}
	return uint32(c.Pop())
}

// stackSize is the push/pop size for the current operand size.
func (c *CPU) stackSize() int {
	if c.opsz32 {
		return 4
	}
	return 2
}

// dataSeg is the segment of a DS-default data access (string source,
// XLAT, moffs): DS unless a prefix overrides it.
func (c *CPU) dataSeg() uint16 {
	if c.segOver >= 0 {
		return c.S[c.segOver]
	}
	return c.S[DS]
}
