package w32

// Windows structured exception handling, enough for Delphi's exceptions:
// RaiseException walks the thread's fs:[0] handler chain; RtlUnwind runs
// the handlers being unwound and pops them. Delphi's handlers don't return
// to the dispatcher: they jump into the except block, which CallGuest's
// HostUnwind mechanism absorbs.

const (
	excNoncontinuable = 1
	excUnwinding      = 2
	excExitUnwind     = 4

	excContinueExecution = 0
	excContinueSearch    = 1

	sehChainEnd = 0xFFFFFFFF

	excRecordSize = 80
	contextSize   = 0x2cc
)

// sehFrame lays out EXCEPTION_RECORD, CONTEXT and a dispatcher context on
// the guest stack below the current ESP, and moves ESP below them.
func (m *Machine) sehFrame() (rec, ctx, disp uint32) {
	c := m.CPU
	sp := (c.R[ESP] - excRecordSize - contextSize - 64) &^ 15
	rec, ctx, disp = sp, sp+excRecordSize, sp+excRecordSize+contextSize
	for a := sp; a < disp+16; a += 4 {
		c.W32(a, 0)
	}
	c.R[ESP] = sp - 16
	return
}

func (m *Machine) fillContext(ctx, eip, esp uint32) {
	c := m.CPU
	c.W32(ctx, 0x10007) // CONTEXT_FULL
	for off, v := range map[uint32]uint32{
		0x9c: c.R[EDI], 0xa0: c.R[ESI], 0xa4: c.R[EBX], 0xa8: c.R[EDX], 0xac: c.R[ECX],
		0xb0: c.R[EAX], 0xb4: c.R[EBP], 0xb8: eip, 0xbc: 0x1b, 0xc0: c.Flags(), 0xc4: esp, 0xc8: 0x23,
	} {
		c.W32(ctx+off, v)
	}
}

func registerSEH(m *Machine) {
	raise := func(m *Machine, a []uint32) uint32 {
		c := m.CPU
		// ESP is restored explicitly on a normal return; not with defer,
		// which would also run while a HostUnwind passes through.
		saved := c.R[ESP]
		retAddr := c.R32(c.R[ESP])
		callerESP := c.R[ESP] + 4 + 16 // after the stdcall return
		code, flags, nargs, argp := a[0], a[1]&excNoncontinuable, min(a[2], 15), a[3]
		rec, ctx, disp := m.sehFrame()
		c.W32(rec, code)
		c.W32(rec+4, flags)
		c.W32(rec+12, retAddr)
		c.W32(rec+16, nargs)
		for i := uint32(0); i < nargs; i++ {
			c.W32(rec+20+4*i, c.R32(argp+4*i))
		}
		m.fillContext(ctx, retAddr, callerESP)
		m.logf("RaiseException %08x at %08x [%s]", code, retAddr, m.ModuleAt(retAddr))
		for reg := c.R32(c.FSBase); reg != sehChainEnd && reg != 0; reg = c.R32(reg) {
			handler := c.R32(reg + 4)
			r, err := m.CallGuest(handler, 0, rec, reg, ctx, disp)
			if err != nil {
				panic(err)
			}
			if r == excContinueExecution && flags&excNoncontinuable == 0 {
				c.R[ESP] = saved
				return 0 // resume after the RaiseException call
			}
		}
		stopf("unhandled exception %08x raised at %08x [%s]", code, retAddr, m.ModuleAt(retAddr))
		return 0
	}
	unwind := func(m *Machine, a []uint32) uint32 {
		c := m.CPU
		saved := c.R[ESP]
		target, rec := a[0], a[2]
		_, ctx, disp := m.sehFrame()
		if rec == 0 {
			rec, _, _ = m.sehFrame()
			c.W32(rec, 0xC0000027) // STATUS_UNWIND
		}
		flags := c.R32(rec+4) | excUnwinding
		if target == 0 {
			flags |= excExitUnwind
		}
		c.W32(rec+4, flags)
		m.fillContext(ctx, c.R32(c.R[ESP]), c.R[ESP])
		for reg := c.R32(c.FSBase); reg != sehChainEnd && reg != 0 && reg != target; {
			handler := c.R32(reg + 4)
			if _, err := m.CallGuest(handler, 0, rec, reg, ctx, disp); err != nil {
				panic(err)
			}
			reg = c.R32(reg)
			c.W32(c.FSBase, reg) // pop the unwound frame
		}
		c.R[ESP] = saved
		return 0
	}
	for _, dll := range []string{"kernel32.dll", "ntdll.dll"} {
		m.def(dll, "RaiseException", 4, raise)
		m.def(dll, "RtlUnwind", 4, unwind)
	}
}
