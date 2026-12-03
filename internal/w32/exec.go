package w32

import (
	"math/bits"

	"github.com/mrdon/twvault/internal/alu"
	"golang.org/x/arch/x86/x86asm"
)

func hasPrefix(in *x86asm.Inst, p x86asm.Prefix) bool {
	for _, q := range in.Prefix {
		if q == 0 {
			break
		}
		if q&0xFF == p&0xFF && q&x86asm.PrefixIgnored == 0 {
			return true
		}
	}
	return false
}

func (c *CPU) exec(in *x86asm.Inst) {
	a0, a1 := in.Args[0], in.Args[1]
	op := in.Op
	switch op {
	case x86asm.NOP, x86asm.FWAIT, x86asm.PAUSE:
	case x86asm.MOV:
		sz := argSize(in, a0)
		c.store(in, a0, sz, c.load(in, a1, sz))
	case x86asm.MOVZX:
		c.store(in, a0, argSize(in, a0), c.load(in, a1, argSize(in, a1)))
	case x86asm.MOVSX:
		s1 := argSize(in, a1)
		c.store(in, a0, argSize(in, a0), sext(c.load(in, a1, s1), s1))
	case x86asm.LEA:
		c.store(in, a0, argSize(in, a0), c.ea(a1.(x86asm.Mem))-func() uint32 {
			if a1.(x86asm.Mem).Segment == x86asm.FS {
				return c.FSBase
			}
			return 0
		}())
	case x86asm.XCHG:
		sz := argSize(in, a0)
		x, y := c.load(in, a0, sz), c.load(in, a1, sz)
		c.store(in, a0, sz, y)
		c.store(in, a1, sz, x)
	case x86asm.PUSH:
		sz := in.DataSize / 8
		v := c.load(in, a0, argSize(in, a0))
		if _, ok := a0.(x86asm.Imm); ok {
			v = sext(v, 4)
		}
		if sz == 2 {
			c.R[ESP] -= 2
			c.W16(c.R[ESP], uint16(v))
		} else {
			c.Push(v)
		}
	case x86asm.POP:
		if in.DataSize == 16 {
			v := c.R16(c.R[ESP])
			c.R[ESP] += 2
			c.store(in, a0, 2, uint32(v))
		} else {
			v := c.Pop()
			c.store(in, a0, 4, v)
		}
	case x86asm.PUSHAD:
		sp := c.R[ESP]
		for i := 0; i < 8; i++ {
			if i == ESP {
				c.Push(sp)
			} else {
				c.Push(c.R[i])
			}
		}
	case x86asm.POPAD:
		for i := 7; i >= 0; i-- {
			v := c.Pop()
			if i != ESP {
				c.R[i] = v
			}
		}
	case x86asm.PUSHFD:
		c.Push(c.Flags())
	case x86asm.POPFD:
		c.SetFlags(c.Pop())
	case x86asm.LAHF:
		c.setReg(x86asm.AH, c.Flags()&0xFF)
	case x86asm.SAHF:
		c.SetFlags(c.Flags()&^0xFF | c.getReg(x86asm.AH))

	case x86asm.ADD, x86asm.ADC, x86asm.SUB, x86asm.SBB, x86asm.CMP:
		sz := argSize(in, a0)
		x := c.load(in, a0, sz)
		y := sext(c.load(in, a1, argSize(in, a1)), argSize(in, a1)) & mask(sz)
		var cy uint32
		if (op == x86asm.ADC || op == x86asm.SBB) && c.CF {
			cy = 1
		}
		var r uint32
		if op == x86asm.ADD || op == x86asm.ADC {
			r = c.add(x, y, cy, sz)
		} else {
			r = c.sub(x, y, cy, sz)
		}
		if op != x86asm.CMP {
			c.store(in, a0, sz, r)
		}
	case x86asm.AND, x86asm.OR, x86asm.XOR, x86asm.TEST:
		sz := argSize(in, a0)
		x := c.load(in, a0, sz)
		y := sext(c.load(in, a1, argSize(in, a1)), argSize(in, a1)) & mask(sz)
		var r uint32
		switch op {
		case x86asm.AND, x86asm.TEST:
			r = x & y
		case x86asm.OR:
			r = x | y
		default:
			r = x ^ y
		}
		r = c.logic(r, sz)
		if op != x86asm.TEST {
			c.store(in, a0, sz, r)
		}
	case x86asm.INC, x86asm.DEC:
		sz := argSize(in, a0)
		cf := c.CF
		var r uint32
		if op == x86asm.INC {
			r = c.add(c.load(in, a0, sz), 1, 0, sz)
		} else {
			r = c.sub(c.load(in, a0, sz), 1, 0, sz)
		}
		c.CF = cf
		c.store(in, a0, sz, r)
	case x86asm.NEG:
		sz := argSize(in, a0)
		v := c.load(in, a0, sz)
		r := c.sub(0, v, 0, sz)
		c.CF = v != 0
		c.store(in, a0, sz, r)
	case x86asm.NOT:
		sz := argSize(in, a0)
		c.store(in, a0, sz, ^c.load(in, a0, sz))
	case x86asm.MUL, x86asm.IMUL:
		c.mul(in)
	case x86asm.DIV, x86asm.IDIV:
		c.div(in)
	case x86asm.CDQ:
		if int32(c.R[EAX]) < 0 {
			c.R[EDX] = 0xFFFFFFFF
		} else {
			c.R[EDX] = 0
		}
	case x86asm.CWDE:
		c.R[EAX] = sext(c.R[EAX], 2)
	case x86asm.CBW:
		c.setReg(x86asm.AX, sext(c.R[EAX], 1))
	case x86asm.CWD:
		if int16(c.R[EAX]) < 0 {
			c.setReg(x86asm.DX, 0xFFFF)
		} else {
			c.setReg(x86asm.DX, 0)
		}
	case x86asm.SHL, x86asm.SHR, x86asm.SAR, x86asm.ROL, x86asm.ROR, x86asm.RCL, x86asm.RCR:
		c.shift(in)
	case x86asm.SHLD, x86asm.SHRD:
		sz := argSize(in, a0)
		n := c.load(in, in.Args[2], 1) & 31
		if n == 0 {
			break
		}
		r, f := alu.DoubleShift(op == x86asm.SHRD, c.load(in, a0, sz), c.load(in, a1, sz), n, sz, c.status())
		c.setStatus(f)
		c.store(in, a0, sz, r)
	case x86asm.BT, x86asm.BTS, x86asm.BTR, x86asm.BTC:
		sz := argSize(in, a0)
		n := c.load(in, a1, argSize(in, a1))
		dst := a0
		if mem, ok := a0.(x86asm.Mem); ok {
			if _, isReg := a1.(x86asm.Reg); isReg {
				// Bit string in memory: a register offset is signed and can
				// reach outside the addressed word.
				off := int32(sext(n, argSize(in, a1)))
				mem.Disp += int64(off>>(3+bits.TrailingZeros(uint(sz)))) * int64(sz)
				dst = mem
			}
		}
		n &= uint32(8*sz - 1)
		v := c.load(in, dst, sz)
		c.CF = v>>n&1 != 0
		a0 = dst
		switch op {
		case x86asm.BTS:
			c.store(in, a0, sz, v|1<<n)
		case x86asm.BTR:
			c.store(in, a0, sz, v&^(1<<n))
		case x86asm.BTC:
			c.store(in, a0, sz, v^1<<n)
		}
	case x86asm.BSF, x86asm.BSR:
		sz := argSize(in, a0)
		v := c.load(in, a1, sz)
		c.ZF = v == 0
		if v != 0 {
			if op == x86asm.BSF {
				c.store(in, a0, sz, uint32(bits.TrailingZeros32(v)))
			} else {
				c.store(in, a0, sz, uint32(31-bits.LeadingZeros32(v)))
			}
		}
	case x86asm.BSWAP:
		c.store(in, a0, 4, bits.ReverseBytes32(c.load(in, a0, 4)))
	case x86asm.XADD:
		sz := argSize(in, a0)
		d, s := c.load(in, a0, sz), c.load(in, a1, sz)
		r := c.add(d, s, 0, sz)
		c.store(in, a1, sz, d)
		c.store(in, a0, sz, r)
	case x86asm.CMPXCHG:
		sz := argSize(in, a0)
		d := c.load(in, a0, sz)
		acc := c.R[EAX] & mask(sz)
		c.sub(acc, d, 0, sz)
		if c.ZF {
			c.store(in, a0, sz, c.load(in, a1, sz))
		} else {
			c.store(in, accumulator[sz], sz, d)
		}

	case x86asm.JMP:
		c.EIP = c.load(in, a0, 4)
	case x86asm.CALL:
		t := c.load(in, a0, 4)
		c.Push(c.EIP)
		c.EIP = t
	case x86asm.RET:
		r := c.Pop()
		if a0 != nil {
			c.R[ESP] += c.load(in, a0, 2)
		}
		c.EIP = r
	case x86asm.LEAVE:
		c.R[ESP] = c.R[EBP]
		c.R[EBP] = c.Pop()
	case x86asm.ENTER:
		size := c.load(in, a0, 2)
		c.Push(c.R[EBP])
		c.R[EBP] = c.R[ESP]
		c.R[ESP] -= size
	case x86asm.JO, x86asm.JNO, x86asm.JB, x86asm.JAE, x86asm.JE, x86asm.JNE, x86asm.JBE, x86asm.JA,
		x86asm.JS, x86asm.JNS, x86asm.JP, x86asm.JNP, x86asm.JL, x86asm.JGE, x86asm.JLE, x86asm.JG:
		if c.cond(op) {
			c.EIP = c.load(in, a0, 4)
		}
	case x86asm.JECXZ:
		if c.R[ECX] == 0 {
			c.EIP = c.load(in, a0, 4)
		}
	case x86asm.LOOP:
		c.R[ECX]--
		if c.R[ECX] != 0 {
			c.EIP = c.load(in, a0, 4)
		}
	case x86asm.SETO, x86asm.SETNO, x86asm.SETB, x86asm.SETAE, x86asm.SETE, x86asm.SETNE, x86asm.SETBE, x86asm.SETA,
		x86asm.SETS, x86asm.SETNS, x86asm.SETP, x86asm.SETNP, x86asm.SETL, x86asm.SETGE, x86asm.SETLE, x86asm.SETG:
		v := uint32(0)
		if c.cond(op) {
			v = 1
		}
		c.store(in, a0, 1, v)
	case x86asm.CLD:
		c.DF = false
	case x86asm.STD:
		c.DF = true
	case x86asm.CLC:
		c.CF = false
	case x86asm.STC:
		c.CF = true
	case x86asm.CMC:
		c.CF = !c.CF

	case x86asm.MOVSB, x86asm.MOVSW, x86asm.MOVSD, x86asm.STOSB, x86asm.STOSW, x86asm.STOSD,
		x86asm.LODSB, x86asm.LODSW, x86asm.LODSD, x86asm.SCASB, x86asm.SCASW, x86asm.SCASD,
		x86asm.CMPSB, x86asm.CMPSW, x86asm.CMPSD:
		c.str(in)
	case x86asm.CPUID:
		// A Pentium III-class CPU: FPU, TSC, CX8, CMOV.
		switch c.R[EAX] {
		case 0:
			c.R[EAX] = 1
			c.R[EBX], c.R[EDX], c.R[ECX] = 0x756e6547, 0x49656e69, 0x6c65746e // "GenuineIntel"
		default:
			c.R[EAX], c.R[EBX], c.R[ECX], c.R[EDX] = 0x683, 0, 0, 1|1<<4|1<<8|1<<15
		}
	case x86asm.RDTSC:
		c.R[EAX], c.R[EDX] = uint32(c.Steps), uint32(c.Steps>>32)
	case x86asm.CMOVO, x86asm.CMOVNO, x86asm.CMOVB, x86asm.CMOVAE, x86asm.CMOVE, x86asm.CMOVNE,
		x86asm.CMOVBE, x86asm.CMOVA, x86asm.CMOVS, x86asm.CMOVNS, x86asm.CMOVP, x86asm.CMOVNP,
		x86asm.CMOVL, x86asm.CMOVGE, x86asm.CMOVLE, x86asm.CMOVG:
		sz := argSize(in, a0)
		v := c.load(in, a1, sz) // CMOV always reads its source
		if c.cond(op) {
			c.store(in, a0, sz, v)
		}
	case x86asm.INT:
		stopf("INT %v at %#08x", a0, c.LastEIP)
	default:
		if c.execFPU(in) {
			return
		}
		stopf("unimplemented instruction %v at %#08x", in, c.LastEIP)
	}
}

func (c *CPU) mul(in *x86asm.Inst) {
	a0 := in.Args[0]
	if in.Args[1] != nil { // two/three-operand IMUL
		sz := argSize(in, a0)
		x := int64(int32(sext(c.load(in, a0, sz), sz)))
		src := in.Args[1]
		if in.Args[2] != nil {
			x = int64(int32(sext(c.load(in, src, argSize(in, src)), argSize(in, src))))
			src = in.Args[2]
		}
		y := int64(int32(sext(c.load(in, src, argSize(in, src)), argSize(in, src))))
		r := x * y
		res := uint32(r) & mask(sz)
		c.CF = int64(int32(sext(res, sz))) != r
		c.OF = c.CF
		c.store(in, a0, sz, res)
		return
	}
	sz := argSize(in, a0)
	a, _ := c.mulDivRegs(sz)
	lo, hi, f := alu.Mul(a, c.load(in, a0, sz), sz, in.Op == x86asm.IMUL, c.status())
	c.setStatus(f)
	c.setMulDivRegs(sz, lo, hi)
}

// mulDivRegs returns the accumulator and its extension for an operand of
// sz bytes: AL/AH, AX/DX or EAX/EDX.
func (c *CPU) mulDivRegs(sz int) (lo, hi uint32) {
	switch sz {
	case 1:
		return c.R[EAX] & 0xFF, c.R[EAX] >> 8 & 0xFF
	case 2:
		return c.R[EAX] & 0xFFFF, c.R[EDX] & 0xFFFF
	}
	return c.R[EAX], c.R[EDX]
}

func (c *CPU) setMulDivRegs(sz int, lo, hi uint32) {
	switch sz {
	case 1:
		c.setReg(x86asm.AL, lo)
		c.setReg(x86asm.AH, hi)
	case 2:
		c.setReg(x86asm.AX, lo)
		c.setReg(x86asm.DX, hi)
	default:
		c.R[EAX], c.R[EDX] = lo, hi
	}
}

func (c *CPU) div(in *x86asm.Inst) {
	sz := argSize(in, in.Args[0])
	lo, hi := c.mulDivRegs(sz) // the dividend, hi:lo
	q, r, ok := alu.Div(hi, lo, c.load(in, in.Args[0], sz), sz, in.Op == x86asm.IDIV)
	if !ok {
		stopf("divide error at %#08x", c.LastEIP)
	}
	c.setMulDivRegs(sz, q, r)
}

// shiftOp maps x86asm's group-2 instructions to internal/alu's.
func shiftOp(op x86asm.Op) int {
	switch op {
	case x86asm.ROL:
		return alu.ROL
	case x86asm.ROR:
		return alu.ROR
	case x86asm.RCL:
		return alu.RCL
	case x86asm.RCR:
		return alu.RCR
	case x86asm.SHL:
		return alu.SHL
	case x86asm.SHR:
		return alu.SHR
	}
	return alu.SAR
}

func (c *CPU) shift(in *x86asm.Inst) {
	a0 := in.Args[0]
	sz := argSize(in, a0)
	n := uint32(1)
	if in.Args[1] != nil {
		n = c.load(in, in.Args[1], 1)
	}
	if n&31 == 0 {
		return
	}
	r, f := alu.Shift(shiftOp(in.Op), c.load(in, a0, sz), n, sz, c.status())
	c.setStatus(f)
	c.store(in, a0, sz, r)
}

func (c *CPU) str(in *x86asm.Inst) {
	var sz uint32
	switch in.Op {
	case x86asm.MOVSB, x86asm.STOSB, x86asm.LODSB, x86asm.SCASB, x86asm.CMPSB:
		sz = 1
	case x86asm.MOVSW, x86asm.STOSW, x86asm.LODSW, x86asm.SCASW, x86asm.CMPSW:
		sz = 2
	default:
		sz = 4
	}
	step := sz
	if c.DF {
		step = -sz
	}
	rep := hasPrefix(in, x86asm.PrefixREP)
	repn := hasPrefix(in, x86asm.PrefixREPN)
	rd := func(a uint32) uint32 {
		switch sz {
		case 1:
			return uint32(c.R8(a))
		case 2:
			return uint32(c.R16(a))
		}
		return c.R32(a)
	}
	wr := func(a, v uint32) {
		switch sz {
		case 1:
			c.W8(a, byte(v))
		case 2:
			c.W16(a, uint16(v))
		default:
			c.W32(a, v)
		}
	}
	for {
		if (rep || repn) && c.R[ECX] == 0 {
			return
		}
		cmp := false
		switch in.Op {
		case x86asm.MOVSB, x86asm.MOVSW, x86asm.MOVSD:
			wr(c.R[EDI], rd(c.R[ESI]))
			c.R[ESI] += step
			c.R[EDI] += step
		case x86asm.STOSB, x86asm.STOSW, x86asm.STOSD:
			wr(c.R[EDI], c.R[EAX]&mask(int(sz)))
			c.R[EDI] += step
		case x86asm.LODSB, x86asm.LODSW, x86asm.LODSD:
			c.store(in, accumulator[sz], int(sz), rd(c.R[ESI]))
			c.R[ESI] += step
		case x86asm.SCASB, x86asm.SCASW, x86asm.SCASD:
			c.sub(c.R[EAX]&mask(int(sz)), rd(c.R[EDI]), 0, int(sz))
			c.R[EDI] += step
			cmp = true
		case x86asm.CMPSB, x86asm.CMPSW, x86asm.CMPSD:
			c.sub(rd(c.R[ESI]), rd(c.R[EDI]), 0, int(sz))
			c.R[ESI] += step
			c.R[EDI] += step
			cmp = true
		}
		if !rep && !repn {
			return
		}
		c.R[ECX]--
		if cmp && ((rep && !c.ZF) || (repn && c.ZF)) {
			return
		}
	}
}

// accumulator is AL, AX or EAX by operand size in bytes.
var accumulator = [5]x86asm.Reg{1: x86asm.AL, 2: x86asm.AX, 4: x86asm.EAX}
