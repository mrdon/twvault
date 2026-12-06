package cpu

// idx reads an address-sized index register (SI/DI/CX/BX or their 32-bit
// forms under a 67h prefix).
func (c *CPU) idx(i int) uint32 {
	if c.adsz32 {
		return c.Reg32(i)
	}
	return uint32(c.R[i])
}

func (c *CPU) setIdx(i int, v uint32) {
	if c.adsz32 {
		c.SetReg32(i, v)
	} else {
		c.R[i] = uint16(v)
	}
}

func (c *CPU) strDelta(sz int) uint32 {
	if c.flag(FlagDF) {
		return uint32(-sz)
	}
	return uint32(sz)
}

// stringOp executes MOVS/CMPS/STOS/LODS/SCAS with optional REP prefix.
func (c *CPU) stringOp(op byte) {
	sz := c.opSize(op&1 != 0)
	d := c.strDelta(sz)
	src := c.dataSeg()
	if c.rep != 0 && !c.adsz32 && sz < 4 && (op == 0xA4 || op == 0xA5 || op == 0xAA || op == 0xAB) {
		c.repMoveStore(op, uint16(d), src)
		return
	}
	compare := op == 0xA6 || op == 0xA7 || op == 0xAE || op == 0xAF
	for {
		if c.rep != 0 && c.idx(CX) == 0 {
			return
		}
		si, di := c.idx(SI), c.idx(DI)
		switch op {
		case 0xA4, 0xA5:
			c.writeMem(c.S[ES], di, sz, c.readMem(src, si, sz))
			c.setIdx(SI, si+d)
			c.setIdx(DI, di+d)
		case 0xA6, 0xA7:
			c.alu(opCMP, c.readMem(src, si, sz), c.readMem(c.S[ES], di, sz), sz)
			c.setIdx(SI, si+d)
			c.setIdx(DI, di+d)
		case 0xAA, 0xAB:
			c.writeMem(c.S[ES], di, sz, c.gr(AX, sz))
			c.setIdx(DI, di+d)
		case 0xAC, 0xAD:
			c.setGR(AX, sz, c.readMem(src, si, sz))
			c.setIdx(SI, si+d)
		case 0xAE, 0xAF:
			c.alu(opCMP, c.gr(AX, sz), c.readMem(c.S[ES], di, sz), sz)
			c.setIdx(DI, di+d)
		}
		if c.rep == 0 {
			return
		}
		c.setIdx(CX, c.idx(CX)-1)
		if compare {
			if c.rep == 0xF3 && !c.flag(FlagZF) {
				return
			}
			if c.rep == 0xF2 && c.flag(FlagZF) {
				return
			}
		}
	}
}

// repMoveStore is REP MOVSB/MOVSW/STOSB/STOSW with 16-bit addressing,
// the loop of stringOp with the registers kept in locals: Turbo Pascal
// moves and fills memory this way. It copies byte by byte in the same
// order (each word read before it is written), so overlapping moves
// smear just as they do one iteration at a time.
func (c *CPU) repMoveStore(op byte, d uint16, src uint16) {
	const m = 0xFFFFF
	mem := c.Mem
	cx, si, di := c.R[CX], c.R[SI], c.R[DI]
	ds, es := uint32(src)<<4, uint32(c.S[ES])<<4
	switch op {
	case 0xA4:
		for ; cx != 0; cx-- {
			mem[(es+uint32(di))&m] = mem[(ds+uint32(si))&m]
			si += d
			di += d
		}
	case 0xA5:
		for ; cx != 0; cx-- {
			lo, hi := mem[(ds+uint32(si))&m], mem[(ds+uint32(si+1))&m]
			mem[(es+uint32(di))&m] = lo
			mem[(es+uint32(di+1))&m] = hi
			si += d
			di += d
		}
	case 0xAA:
		al := byte(c.R[AX])
		for ; cx != 0; cx-- {
			mem[(es+uint32(di))&m] = al
			di += d
		}
	case 0xAB:
		lo, hi := byte(c.R[AX]), byte(c.R[AX]>>8)
		for ; cx != 0; cx-- {
			mem[(es+uint32(di))&m] = lo
			mem[(es+uint32(di+1))&m] = hi
			di += d
		}
	}
	c.R[CX], c.R[SI], c.R[DI] = cx, si, di
}

// stringIO executes INS/OUTS.
func (c *CPU) stringIO(op byte) {
	sz := c.opSize(op&1 != 0)
	d := c.strDelta(sz)
	for {
		if c.rep != 0 && c.idx(CX) == 0 {
			return
		}
		switch op {
		case 0x6C, 0x6D:
			di := c.idx(DI)
			c.writeMem(c.S[ES], di, sz, c.in(c.R[DX], sz))
			c.setIdx(DI, di+d)
		case 0x6E, 0x6F:
			si := c.idx(SI)
			c.out(c.R[DX], sz, c.readMem(c.dataSeg(), si, sz))
			c.setIdx(SI, si+d)
		}
		if c.rep == 0 {
			return
		}
		c.setIdx(CX, c.idx(CX)-1)
	}
}

// daa/das follow 8086 hardware: when AF is set on input, the high-nibble
// threshold is 0x9F rather than 0x99.
func (c *CPU) daa() {
	al := c.AL()
	cf := c.flag(FlagCF)
	limit := byte(0x99)
	if c.flag(FlagAF) && c.Model < Model386 {
		limit = 0x9F
	}
	if al&0x0F > 9 || c.flag(FlagAF) {
		c.SetAL(al + 6)
		c.setFlag(FlagAF, true)
	} else {
		c.setFlag(FlagAF, false)
	}
	if al > limit || cf {
		c.SetAL(c.AL() + 0x60)
		c.setFlag(FlagCF, true)
	} else {
		c.setFlag(FlagCF, false)
	}
	c.setSZP(uint32(c.AL()), 1)
}

func (c *CPU) das() {
	al := c.AL()
	cf := c.flag(FlagCF)
	limit := byte(0x99)
	if c.flag(FlagAF) && c.Model < Model386 {
		limit = 0x9F
	}
	borrow := false
	if al&0x0F > 9 || c.flag(FlagAF) {
		c.SetAL(al - 6)
		c.setFlag(FlagAF, true)
		// the 386 also carries the borrow from AL-6 into CF
		borrow = c.Model >= Model386 && al < 6
	} else {
		c.setFlag(FlagAF, false)
	}
	if al > limit || cf {
		c.SetAL(c.AL() - 0x60)
		c.setFlag(FlagCF, true)
	} else {
		c.setFlag(FlagCF, borrow)
	}
	c.setSZP(uint32(c.AL()), 1)
}

func (c *CPU) aaa() {
	if c.AL()&0x0F > 9 || c.flag(FlagAF) {
		if c.Model >= Model386 {
			c.R[AX] += 0x106 // 286+: the carry from AL+6 reaches AH
		} else {
			c.SetAL(c.AL() + 6)
			c.SetAH(c.AH() + 1)
		}
		c.setFlag(FlagAF, true)
		c.setFlag(FlagCF, true)
	} else {
		c.setFlag(FlagAF, false)
		c.setFlag(FlagCF, false)
	}
	c.SetAL(c.AL() & 0x0F)
}

func (c *CPU) aas() {
	if c.AL()&0x0F > 9 || c.flag(FlagAF) {
		if c.Model >= Model386 {
			c.R[AX] -= 6 // 286+: the borrow from AL-6 reaches AH
			c.SetAH(c.AH() - 1)
		} else {
			c.SetAL(c.AL() - 6)
			c.SetAH(c.AH() - 1)
		}
		c.setFlag(FlagAF, true)
		c.setFlag(FlagCF, true)
	} else {
		c.setFlag(FlagAF, false)
		c.setFlag(FlagCF, false)
	}
	c.SetAL(c.AL() & 0x0F)
}
