// Package x87 is the numeric coprocessor shared by the real-mode
// interpreter (internal/cpu) and the Win32 one (internal/w32): register
// stack, tags, status and control words, and the arithmetic. Each
// interpreter decodes x87 instructions its own way and calls in here.
//
// Values are held as float64, so 80-bit extended precision is rounded to
// double; that is ample for Turbo Pascal and Delphi programs. A register
// also remembers the exact bits of a 64-bit integer or 80-bit real it was
// loaded from (until it changes), so code that copies memory 8 or 10
// bytes at a time through the FPU (FILD/FISTP qword, as Delphi does)
// round-trips it bit for bit. Exceptions only set status flags (as if
// masked).
package x87

import "math"

// FPU is an 80387-compatible coprocessor.
type FPU struct {
	St  [8]float64 // by physical register
	Tag [8]byte    // per physical register: TagValid, TagZero, TagSpecial, TagEmpty
	Top int
	CW  uint16
	SW  uint16 // without TOP; see Status

	raw [8]exact // by physical register
}

const (
	TagValid = iota
	TagZero
	TagSpecial
	TagEmpty
)

// Status word bits.
const (
	IE = 1 << 0
	DE = 1 << 1
	ZE = 1 << 2
	OE = 1 << 3
	UE = 1 << 4
	PE = 1 << 5
	SF = 1 << 6
	ES = 1 << 7
	C0 = 1 << 8
	C1 = 1 << 9
	C2 = 1 << 10
	C3 = 1 << 14
	B  = 1 << 15

	CC = C0 | C1 | C2 | C3
)

// New returns a coprocessor in its FNINIT state.
func New() *FPU {
	f := &FPU{}
	f.Init()
	return f
}

// Init is FNINIT.
func (f *FPU) Init() {
	*f = FPU{CW: 0x037F}
	for i := range f.Tag {
		f.Tag[i] = TagEmpty
	}
}

// Status is the status word including TOP.
func (f *FPU) Status() uint16 {
	return f.SW&^(7<<11) | uint16(f.Top&7)<<11
}

func (f *FPU) SetStatus(v uint16) {
	f.SW = v &^ (7 << 11)
	f.Top = int(v>>11) & 7
}

func tagOf(v float64) byte {
	switch {
	case v == 0:
		return TagZero
	case math.IsInf(v, 0) || math.IsNaN(v):
		return TagSpecial
	}
	return TagValid
}

func (f *FPU) TagWord() uint16 {
	var w uint16
	for i := 7; i >= 0; i-- {
		w = w<<2 | uint16(f.Tag[i])
	}
	return w
}

// SetTagWord loads a tag word: only empty-or-not is taken from it, the
// rest from the register contents (as FLDENV does).
func (f *FPU) SetTagWord(w uint16) {
	for i := 0; i < 8; i++ {
		t := byte(w>>(2*i)) & 3
		if t != TagEmpty {
			t = tagOf(f.St[i])
		}
		f.Tag[i] = t
	}
}

// Phys is the physical register holding ST(i).
func (f *FPU) Phys(i int) int { return (f.Top + i) & 7 }

// Get returns ST(i), flagging stack underflow if it is empty.
func (f *FPU) Get(i int) float64 {
	p := f.Phys(i)
	if f.Tag[p] == TagEmpty {
		f.SW |= IE | SF
		f.SW &^= C1
		return math.NaN()
	}
	return f.St[p]
}

// Set stores v in ST(i).
func (f *FPU) Set(i int, v float64) {
	p := f.Phys(i)
	f.St[p] = v
	f.Tag[p] = tagOf(v)
	f.raw[p] = exact{}
}

// SetPhys stores v in physical register p (FRSTOR), leaving its tag.
func (f *FPU) SetPhys(p int, v float64) {
	f.St[p] = v
	f.raw[p] = exact{}
}

func (f *FPU) Empty(i int) bool { return f.Tag[f.Phys(i)] == TagEmpty }

// Push pushes v, flagging stack overflow if ST(7) was in use.
func (f *FPU) Push(v float64) { f.push(v) }

// push is Push, reporting false on a stack overflow (v was lost).
func (f *FPU) push(v float64) bool {
	f.Top = (f.Top - 1) & 7
	if f.Tag[f.Top] != TagEmpty {
		f.SW |= IE | SF | C1
		f.Set(0, math.NaN())
		return false
	}
	f.Set(0, v)
	return true
}

func (f *FPU) Pop() {
	f.Tag[f.Top] = TagEmpty
	f.raw[f.Top] = exact{}
	f.Top = (f.Top + 1) & 7
}

// Free is FFREE ST(i).
func (f *FPU) Free(i int) {
	f.Tag[f.Phys(i)] = TagEmpty
	f.raw[f.Phys(i)] = exact{}
}

func (f *FPU) IncTop() { f.Top = (f.Top + 1) & 7 }
func (f *FPU) DecTop() { f.Top = (f.Top - 1) & 7 }

// PushST is FLD ST(i): the copy keeps ST(i)'s exact bits.
func (f *FPU) PushST(i int) {
	v, r := f.Get(i), f.raw[f.Phys(i)]
	if f.push(v) {
		f.raw[f.Top] = r
	}
}

// StoreST is FST ST(i): ST(0) into ST(i), exact bits included.
func (f *FPU) StoreST(i int) {
	v, r := f.Get(0), f.raw[f.Top]
	f.Set(i, v)
	f.raw[f.Phys(i)] = r
}

// Exchange is FXCH ST(i).
func (f *FPU) Exchange(i int) {
	a, b := f.Get(0), f.Get(i)
	ra, rb := f.raw[f.Top], f.raw[f.Phys(i)]
	f.Set(0, b)
	f.Set(i, a)
	f.raw[f.Top], f.raw[f.Phys(i)] = rb, ra
}
