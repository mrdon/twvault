package w32

import (
	"math"

	"github.com/mrdon/twvault/internal/x87"
	"golang.org/x/arch/x86/x86asm"
)

// x87 instructions, as x86asm decodes them, run on the coprocessor shared
// with the real-mode interpreter (internal/x87).

func stIndex(a x86asm.Arg) (int, bool) {
	if r, ok := a.(x86asm.Reg); ok && r >= x86asm.F0 && r <= x86asm.F7 {
		return int(r - x86asm.F0), true
	}
	return 0, false
}

// memBytes is the x87 memory operand size; x86asm leaves it 0 for some
// forms (80-bit FLD/FSTP, 64-bit FILD/FISTP), so derive it from the opcode.
func memBytes(in *x86asm.Inst) int {
	if in.MemBytes != 0 {
		return in.MemBytes
	}
	op := byte(in.Opcode >> 24)
	reg := byte(in.Opcode>>16) >> 3 & 7
	switch op {
	case 0xD8, 0xD9, 0xDA:
		return 4
	case 0xDB:
		if reg == 5 || reg == 7 {
			return 10
		}
		return 4
	case 0xDC, 0xDD:
		return 8
	case 0xDE:
		return 2
	case 0xDF:
		if reg == 5 || reg == 7 {
			return 8
		}
		return 2
	}
	return 0
}

func (c *CPU) r64(a uint32) uint64 { return uint64(c.R32(a)) | uint64(c.R32(a+4))<<32 }

func (c *CPU) w64(a uint32, v uint64) {
	c.W32(a, uint32(v))
	c.W32(a+4, uint32(v>>32))
}

// fload reads ST(i) or a memory operand (by size and instruction kind) as
// a float.
func (c *CPU) fload(in *x86asm.Inst, a x86asm.Arg, integer bool) float64 {
	if i, ok := stIndex(a); ok {
		return c.FPU.Get(i)
	}
	ad := c.ea(a.(x86asm.Mem))
	switch n := memBytes(in); {
	case integer && n == 2:
		return float64(int16(c.R16(ad)))
	case integer && n == 4:
		return float64(int32(c.R32(ad)))
	case integer && n == 8:
		return float64(int64(c.r64(ad)))
	case !integer && n == 4:
		return float64(math.Float32frombits(c.R32(ad)))
	case !integer && n == 8:
		return math.Float64frombits(c.r64(ad))
	case !integer && n == 10:
		return x87.Ext80ToFloat(c.r64(ad), c.R16(ad+8))
	}
	stopf("fload size %d: %v at %#08x", memBytes(in), in, c.LastEIP)
	return 0
}

// transcend maps x86asm's D9 F0-FF operations to internal/x87's.
var transcend = map[x86asm.Op]byte{
	x86asm.F2XM1: x87.F2XM1, x86asm.FYL2X: x87.FYL2X, x86asm.FPTAN: x87.FPTAN,
	x86asm.FPATAN: x87.FPATAN, x86asm.FXTRACT: x87.FXTRACT, x86asm.FPREM1: x87.FPREM1,
	x86asm.FDECSTP: x87.FDECSTP, x86asm.FINCSTP: x87.FINCSTP, x86asm.FPREM: x87.FPREM,
	x86asm.FYL2XP1: x87.FYL2XP1, x86asm.FSQRT: x87.FSQRT, x86asm.FSINCOS: x87.FSINCOS,
	x86asm.FRNDINT: x87.FRNDINT, x86asm.FSCALE: x87.FSCALE, x86asm.FSIN: x87.FSIN,
	x86asm.FCOS: x87.FCOS,
}

// arithOp maps x86asm's arithmetic instructions to internal/x87's
// operation and whether they pop.
var arithOp = map[x86asm.Op]struct {
	op  byte
	pop bool
}{
	x86asm.FADD: {x87.OpAdd, false}, x86asm.FIADD: {x87.OpAdd, false}, x86asm.FADDP: {x87.OpAdd, true},
	x86asm.FMUL: {x87.OpMul, false}, x86asm.FIMUL: {x87.OpMul, false}, x86asm.FMULP: {x87.OpMul, true},
	x86asm.FSUB: {x87.OpSub, false}, x86asm.FISUB: {x87.OpSub, false}, x86asm.FSUBP: {x87.OpSub, true},
	x86asm.FSUBR: {x87.OpSubR, false}, x86asm.FISUBR: {x87.OpSubR, false}, x86asm.FSUBRP: {x87.OpSubR, true},
	x86asm.FDIV: {x87.OpDiv, false}, x86asm.FIDIV: {x87.OpDiv, false}, x86asm.FDIVP: {x87.OpDiv, true},
	x86asm.FDIVR: {x87.OpDivR, false}, x86asm.FIDIVR: {x87.OpDivR, false}, x86asm.FDIVRP: {x87.OpDivR, true},
}

// execFPU runs an x87 instruction; false if op is not an x87 instruction.
func (c *CPU) execFPU(in *x86asm.Inst) bool {
	if c.FPU == nil {
		c.FPU = x87.New()
	}
	f := c.FPU
	a0, a1 := in.Args[0], in.Args[1]
	if a, ok := arithOp[in.Op]; ok {
		integer := in.Op == x86asm.FIADD || in.Op == x86asm.FIMUL || in.Op == x86asm.FISUB ||
			in.Op == x86asm.FISUBR || in.Op == x86asm.FIDIV || in.Op == x86asm.FIDIVR
		// Two-operand register forms are "dst, src"; memory forms are ST0 op m.
		if a1 != nil {
			d, _ := stIndex(a0)
			f.Set(d, f.Arith(a.op, f.Get(d), c.fload(in, a1, false)))
		} else {
			f.Set(0, f.Arith(a.op, f.Get(0), c.fload(in, a0, integer)))
		}
		if a.pop {
			f.Pop()
		}
		return true
	}
	if n, ok := transcend[in.Op]; ok {
		f.Transcend(n)
		return true
	}
	switch in.Op {
	case x86asm.FLD:
		if i, ok := stIndex(a0); ok {
			f.PushST(i)
		} else if memBytes(in) == 10 {
			f.LoadExt80(c.ReadBytes(c.ea(a0.(x86asm.Mem)), 10))
		} else {
			f.Push(c.fload(in, a0, false))
		}
	case x86asm.FILD:
		if memBytes(in) == 8 {
			f.LoadInt64(int64(c.r64(c.ea(a0.(x86asm.Mem)))))
		} else {
			f.Push(c.fload(in, a0, true))
		}
	case x86asm.FST, x86asm.FSTP:
		if i, ok := stIndex(a0); ok {
			f.StoreST(i)
		} else {
			ad := c.ea(a0.(x86asm.Mem))
			switch memBytes(in) {
			case 4:
				c.W32(ad, math.Float32bits(float32(f.Get(0))))
			case 8:
				c.w64(ad, math.Float64bits(f.Get(0)))
			case 10:
				b := f.Ext80()
				c.WriteBytes(ad, b[:])
			default:
				stopf("fst size %d: %v at %#08x", memBytes(in), in, c.LastEIP)
			}
		}
		if in.Op == x86asm.FSTP {
			f.Pop()
		}
	case x86asm.FIST, x86asm.FISTP:
		ad := c.ea(a0.(x86asm.Mem))
		switch memBytes(in) {
		case 2:
			c.W16(ad, uint16(f.ToInt(f.Get(0), 16)))
		case 4:
			c.W32(ad, uint32(f.ToInt(f.Get(0), 32)))
		default:
			c.w64(ad, uint64(f.Int64()))
		}
		if in.Op == x86asm.FISTP {
			f.Pop()
		}
	case x86asm.FBSTP:
		b := f.BCD()
		c.WriteBytes(c.ea(a0.(x86asm.Mem)), b[:])
		f.Pop()
	case x86asm.FBLD:
		f.LoadBCD(c.ReadBytes(c.ea(a0.(x86asm.Mem)), 10))
	case x86asm.FLD1:
		f.Push(x87.Constants[0])
	case x86asm.FLDL2T:
		f.Push(x87.Constants[1])
	case x86asm.FLDL2E:
		f.Push(x87.Constants[2])
	case x86asm.FLDPI:
		f.Push(x87.Constants[3])
	case x86asm.FLDLG2:
		f.Push(x87.Constants[4])
	case x86asm.FLDLN2:
		f.Push(x87.Constants[5])
	case x86asm.FLDZ:
		f.Push(x87.Constants[6])
	case x86asm.FXCH:
		i := 1
		if a0 != nil {
			if j, ok := stIndex(a0); ok && j != 0 {
				i = j
			} else if j, ok := stIndex(a1); ok {
				i = j
			}
		}
		f.Exchange(i)
	case x86asm.FCOM, x86asm.FCOMP, x86asm.FUCOM, x86asm.FUCOMP, x86asm.FICOM, x86asm.FICOMP:
		var y float64
		switch {
		case a1 != nil:
			y = c.fload(in, a1, false)
		case a0 != nil:
			y = c.fload(in, a0, in.Op == x86asm.FICOM || in.Op == x86asm.FICOMP)
		default:
			y = f.Get(1)
		}
		f.Compare(f.Get(0), y)
		if in.Op == x86asm.FCOMP || in.Op == x86asm.FUCOMP || in.Op == x86asm.FICOMP {
			f.Pop()
		}
	case x86asm.FCOMPP, x86asm.FUCOMPP:
		f.Compare(f.Get(0), f.Get(1))
		f.Pop()
		f.Pop()
	case x86asm.FTST:
		f.Compare(f.Get(0), 0)
	case x86asm.FCHS:
		f.Set(0, -f.Get(0))
	case x86asm.FABS:
		f.Set(0, math.Abs(f.Get(0)))
	case x86asm.FXAM:
		f.Examine()
	case x86asm.FFREE:
		if i, ok := stIndex(a0); ok {
			f.Free(i)
		}
	case x86asm.FNOP:
	case x86asm.FNINIT:
		f.Init()
	case x86asm.FLDCW:
		f.CW = uint16(c.load(in, a0, 2))
	case x86asm.FNSTCW:
		c.store(in, a0, 2, uint32(f.CW))
	case x86asm.FNSTSW:
		c.store(in, a0, 2, uint32(f.Status()))
	case x86asm.FNCLEX:
		f.SW &^= 0x80FF
	default:
		return false
	}
	return true
}
