package cpu

import "github.com/mrdon/twvault/internal/x87"

// FPU is the 80387 (internal/x87) plus what real-mode FSTENV/FSAVE
// record about the last instruction.
type FPU struct {
	x87.FPU

	// last instruction/operand pointers for FSTENV/FSAVE
	lastIP, lastCS, lastOp uint16
	lastDP, lastDS         uint16
}

// NewFPU returns a coprocessor in its FNINIT state.
func NewFPU() *FPU {
	f := &FPU{}
	f.init()
	return f
}

func (f *FPU) init() {
	f.Init()
	f.lastIP, f.lastCS, f.lastOp, f.lastDP, f.lastDS = 0, 0, 0, 0, 0
}

func (f *FPU) memArith(reg byte, m float64) {
	st0 := f.Get(0)
	switch reg {
	case 2, 3:
		f.Compare(st0, m)
		if reg == 3 {
			f.Pop()
		}
	default:
		f.Set(0, f.Arith(reg, st0, m))
	}
}
