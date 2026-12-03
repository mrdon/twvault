package w32

import (
	"math/bits"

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
		d, s := c.load(in, a0, sz), c.load(in, a1, sz)
		var r uint32
		if op == x86asm.SHLD {
			r = d<<n | s>>(32-n)
			c.CF = d>>(32-n)&1 != 0
		} else {
			r = d>>n | s<<(32-n)
			c.CF = d>>(n-1)&1 != 0
		}
		c.szp(r, sz)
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
	v := c.load(in, a0, sz)
	switch sz {
	case 1:
		var r uint32
		if in.Op == x86asm.MUL {
			r = (c.R[EAX] & 0xFF) * v
			c.CF = r>>8 != 0
		} else {
			r = uint32(int32(int8(c.R[EAX])) * int32(int8(v)))
			c.CF = int32(int8(r)) != int32(int16(r))
		}
		c.setReg(x86asm.AX, r)
	case 2:
		var r uint32
		if in.Op == x86asm.MUL {
			r = (c.R[EAX] & 0xFFFF) * v
			c.CF = r>>16 != 0
		} else {
			r = uint32(int32(int16(c.R[EAX])) * int32(int16(v)))
			c.CF = int32(int16(r)) != int32(r)
		}
		c.setReg(x86asm.AX, r)
		c.setReg(x86asm.DX, r>>16)
	default:
		if in.Op == x86asm.MUL {
			r := uint64(c.R[EAX]) * uint64(v)
			c.R[EAX], c.R[EDX] = uint32(r), uint32(r>>32)
			c.CF = c.R[EDX] != 0
		} else {
			r := int64(int32(c.R[EAX])) * int64(int32(v))
			c.R[EAX], c.R[EDX] = uint32(r), uint32(uint64(r)>>32)
			c.CF = int64(int32(r)) != r
		}
	}
	c.OF = c.CF
}

func (c *CPU) div(in *x86asm.Inst) {
	sz := argSize(in, in.Args[0])
	v := c.load(in, in.Args[0], sz)
	if v == 0 {
		stopf("divide by zero at %#08x", c.LastEIP)
	}
	switch sz {
	case 4:
		if in.Op == x86asm.DIV {
			n := uint64(c.R[EDX])<<32 | uint64(c.R[EAX])
			c.R[EAX], c.R[EDX] = uint32(n/uint64(v)), uint32(n%uint64(v))
		} else {
			n := int64(uint64(c.R[EDX])<<32 | uint64(c.R[EAX]))
			d := int64(int32(v))
			c.R[EAX], c.R[EDX] = uint32(n/d), uint32(n%d)
		}
	case 2:
		n := c.R[EDX]&0xFFFF<<16 | c.R[EAX]&0xFFFF
		var q, r uint32
		if in.Op == x86asm.DIV {
			q, r = n/v, n%v
		} else {
			q, r = uint32(int32(n)/int32(int16(v))), uint32(int32(n)%int32(int16(v)))
		}
		c.setReg(x86asm.AX, q)
		c.setReg(x86asm.DX, r)
	default:
		n := c.R[EAX] & 0xFFFF
		var q, r uint32
		if in.Op == x86asm.DIV {
			q, r = n/v, n%v
		} else {
			q, r = uint32(int32(int16(n))/int32(int8(v))), uint32(int32(int16(n))%int32(int8(v)))
		}
		c.setReg(x86asm.AL, q)
		c.setReg(x86asm.AH, r)
	}
}

func (c *CPU) shift(in *x86asm.Inst) {
	a0 := in.Args[0]
	sz := argSize(in, a0)
	n := uint32(1)
	if in.Args[1] != nil {
		n = c.load(in, in.Args[1], 1)
	}
	n &= 31
	if n == 0 {
		return
	}
	w := uint32(8 * sz)
	m := mask(sz)
	v := c.load(in, a0, sz)
	var r uint32
	switch in.Op {
	case x86asm.SHL:
		r = v << n & m
		c.CF = n <= w && v>>(w-n)&1 != 0
		c.OF = (r&signBit(sz) != 0) != c.CF
		c.szp(r, sz)
	case x86asm.SHR:
		r = v >> n
		c.CF = v>>(n-1)&1 != 0
		c.OF = v&signBit(sz) != 0
		c.szp(r, sz)
	case x86asm.SAR:
		s := int32(sext(v, sz))
		r = uint32(s>>n) & m
		c.CF = uint32(s>>(n-1))&1 != 0
		c.OF = false
		c.szp(r, sz)
	case x86asm.ROL:
		k := n % w
		r = (v<<k | v>>(w-k)) & m
		c.CF = r&1 != 0
	case x86asm.ROR:
		k := n % w
		r = (v>>k | v<<(w-k)) & m
		c.CF = r&signBit(sz) != 0
	case x86asm.RCL, x86asm.RCR:
		r = v
		for i := uint32(0); i < n; i++ {
			cf := c.CF
			if in.Op == x86asm.RCL {
				c.CF = r&signBit(sz) != 0
				r = r << 1 & m
				if cf {
					r |= 1
				}
			} else {
				c.CF = r&1 != 0
				r >>= 1
				if cf {
					r |= signBit(sz)
				}
			}
		}
	}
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
