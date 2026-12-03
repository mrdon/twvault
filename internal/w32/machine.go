package w32

import (
	"fmt"
	"io"
	"strings"
	"sync/atomic"
	"time"
)

// API is an emulated Win32 function: stdcall with N dword arguments.
type API struct {
	N int
	F func(m *Machine, a []uint32) uint32
	// Cdecl: caller pops the arguments.
	Cdecl bool
}

// Machine is one Win32 process.
type Machine struct {
	CPU     *CPU
	Modules map[string]*Module
	byBase  []*Module
	Log     io.Writer
	CmdLine string

	APIs      map[string]API // key "kernel32.dll!CreateFileA"
	emulated  map[string]bool
	thunks    []string
	thunkAddr map[string]uint32
	initOrder []*Module

	heapNext   uint32
	tlsUsed    int
	lastErr    uint32
	strs       map[string]uint32
	handles    map[uint32]*kobj
	nextHandle uint32
	nextTID    uint32
	classes    map[string]*wndClass
	windows    map[uint32]*window
	nextHwnd   uint32
	nextAtom   uint32
	timers     []*timer
	idleCount  int
	MaxIdle    int
	Gate       *Gate
	views      []*kobj // mapped views of files
	Root       string  // host directory for C:\TWGS
	cwd        string
	gthreads   []*gthread
	cur        *gthread
	fatalErr   atomic.Pointer[error] // set from other goroutines (Stop, Deadline)
	quit       chan struct{}         // closed when Start returns; ends parked threads
	resSizes   map[uint32]uint32
	fakeMods   map[uint32]string // handles of system DLLs with no image
	// The program's calendar (Now): the host's time plus clockOff, in loc.
	clockOff time.Duration
	loc      *time.Location
}

const (
	stackTop  = 0x00130000
	stackSize = 0x00100000
	heapBase  = 0x10000000
	tebBase   = 0x7FFDE000
	pebBase   = 0x7FFDF000
)

func NewMachine(log io.Writer) *Machine {
	m := &Machine{
		CPU:       NewCPU(),
		Modules:   map[string]*Module{},
		Log:       log,
		emulated:  map[string]bool{"twgsgate.dll": true},
		thunkAddr: map[string]uint32{},
		quit:      make(chan struct{}),
		heapNext:  heapBase,
		strs:      map[string]uint32{},
	}
	m.thunks = []string{"<host return>"}
	m.APIs = map[string]API{}
	registerKernel32(m)
	registerUser32(m)
	registerMisc(m)
	registerObjects(m)
	registerGUI(m)
	registerGate(m)
	registerResources(m)
	registerSched(m)
	registerSEH(m)
	registerFiles(m)
	m.cwd = winRoot
	m.resSizes = map[uint32]uint32{}
	m.MaxIdle = 50
	c := m.CPU
	c.Map(stackTop-stackSize, stackSize)
	c.R[ESP] = stackTop - 0x10
	c.Map(tebBase, 0x2000)
	c.FSBase = tebBase
	c.W32(tebBase+0, 0xFFFFFFFF) // SEH chain end
	c.W32(tebBase+4, stackTop)
	c.W32(tebBase+8, stackTop-stackSize)
	c.W32(tebBase+0x18, tebBase)
	c.W32(tebBase+0x30, pebBase)
	c.Map(thunkBase, thunkSize)
	c.Map(RetBase, 4*maxCallDepth)
	c.HookLo, c.HookHi = thunkBase, thunkBase+thunkSize
	c.Hook = m.dispatch
	m.initSched()
	return m
}

func (m *Machine) Emulated(dll string) bool { return m.emulated[dll] }

// Alloc returns zeroed guest memory (never freed: spike).
func (m *Machine) Alloc(n uint32) uint32 {
	a := (m.heapNext + 15) &^ 15
	m.CPU.Map(a, n+16)
	m.heapNext = a + n
	return a
}

// AllocPages returns page-aligned zeroed guest memory.
func (m *Machine) AllocPages(n uint32) uint32 {
	a := (m.heapNext + pageSize - 1) &^ (pageSize - 1)
	n = (n + pageSize - 1) &^ (pageSize - 1)
	m.CPU.Map(a, n)
	m.heapNext = a + n
	return a
}

// Str returns a persistent guest copy of s (NUL-terminated).
func (m *Machine) Str(s string) uint32 {
	if a, ok := m.strs[s]; ok {
		return a
	}
	a := m.Alloc(uint32(len(s) + 1))
	m.CPU.WriteBytes(a, append([]byte(s), 0))
	m.strs[s] = a
	return a
}

func (m *Machine) dispatch(c *CPU, addr uint32) {
	i := int(addr-thunkBase) / 4
	if i <= 0 || i >= len(m.thunks) {
		stopf("jump into thunk area %#08x (from %#08x)", addr, c.LastEIP)
	}
	key := m.thunks[i]
	api, ok := m.APIs[key]
	ret := c.R32(c.R[ESP])
	if !ok {
		stopf("UNIMPLEMENTED %s (called from %#08x in %s)", key, ret, m.ModuleAt(ret))
	}
	args := make([]uint32, api.N)
	for j := range args {
		args[j] = c.Arg(j)
	}
	if m.Log != nil {
		dll, fn, _ := strings.Cut(key, "!")
		var sb strings.Builder
		for j, v := range args {
			if j > 0 {
				sb.WriteByte(',')
			}
			fmt.Fprintf(&sb, "%08x", v)
		}
		fmt.Fprintf(m.Log, "T%d Call %s.%s(%s) ret=%08x [%s]\n", m.cur.id,
			strings.ToUpper(strings.TrimSuffix(dll, ".dll")), fn, sb.String(), ret, m.ModuleAt(ret))
	}
	r := api.F(m, args)
	c.R[EAX] = r
	c.Pop()
	if !api.Cdecl {
		c.R[ESP] += uint32(4 * api.N)
	}
	c.EIP = ret
	if m.Log != nil {
		fmt.Fprintf(m.Log, "  -> %08x\n", r)
	}
}

// SetClock makes the program's date and time read t now and run on with
// the host's from there, in t's time zone: a game whose days were moved
// on (as internal/dos's SetClock). Only the calendar moves; tick counts
// and timers measure real elapsed time. Call it before Start.
func (m *Machine) SetClock(t time.Time) {
	m.loc = t.Location()
	m.clockOff = time.Until(t)
}

// Now is the date and time the program sees.
func (m *Machine) Now() time.Time {
	t := time.Now().Add(m.clockOff)
	if m.loc != nil {
		t = t.In(m.loc)
	}
	return t
}

// Stop ends the run at the next thread switch (safe from any goroutine).
func (m *Machine) Stop(reason string) { m.setFatal(fmt.Errorf("%s", reason)) }

// Deadline stops the run (at the next thread switch) after d.
func (m *Machine) Deadline(d time.Duration) {
	time.AfterFunc(d, func() { m.setFatal(fmt.Errorf("time limit %v reached", d)) })
}

// setFatal records why the run must stop; the first reason wins.
func (m *Machine) setFatal(err error) { m.fatalErr.CompareAndSwap(nil, &err) }

func (m *Machine) fatal() error {
	if p := m.fatalErr.Load(); p != nil {
		return *p
	}
	return nil
}

// CallGuest runs fn(args...) (stdcall) in the guest and returns EAX.
func (m *Machine) CallGuest(fn uint32, maxSteps uint64, args ...uint32) (ret uint32, err error) {
	c := m.CPU
	if c.calls >= maxCallDepth {
		stopf("host-to-guest calls nested too deeply")
	}
	retAddr := RetBase + 4*uint32(c.calls)
	c.calls++
	for i := len(args) - 1; i >= 0; i-- {
		c.Push(args[i])
	}
	c.Push(retAddr)
	saved := c.EIP
	c.EIP = fn
	defer func() {
		c.calls--
		if r := recover(); r != nil {
			if u, ok := r.(*HostUnwind); ok && u.Addr == retAddr {
				// Guest code returned here past inner host frames.
				c.EIP = saved
				ret, err = c.R[EAX], nil
				return
			}
			panic(r)
		}
	}()
	err = c.Run(retAddr, maxSteps)
	if err == nil {
		c.EIP = saved
	}
	return c.R[EAX], err
}

// Start loads the program, initialises its DLLs and runs it.
func (m *Machine) Start(path string, maxSteps uint64) error {
	defer close(m.quit)
	// TWGS creates this semaphore; the game refuses to run without it.
	m.newHandle(&kobj{kind: "semaphore", name: "101868052171", signal: true, count: 1})
	exe, err := m.LoadPE(path)
	if err != nil {
		return err
	}
	for _, mod := range m.initOrder {
		if mod.Entry == mod.Base {
			continue
		}
		m.logf("DllMain %s", mod.Name)
		if _, err := m.CallGuest(mod.Entry, maxSteps, mod.Base, 1, 0); err != nil {
			return fmt.Errorf("DllMain %s: %w", mod.Name, err)
		}
	}
	m.logf("entry %s", exe.Name)
	_, err = m.CallGuest(exe.Entry, maxSteps)
	return err
}
