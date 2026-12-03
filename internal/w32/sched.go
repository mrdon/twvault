package w32

import (
	"fmt"
	"runtime"
	"time"

	"golang.org/x/arch/x86/x86asm"
)

// Guest threads: one goroutine each, but only the baton holder runs.
// Switches happen when a thread blocks and every YieldEvery instructions,
// so scheduling is cooperative and deterministic apart from wall-clock timers.

type gthread struct {
	id        uint32
	cpu       *CPU
	wake      chan struct{}
	blocked   func() bool // nil: runnable; else runnable once it returns true
	suspended int
	done      bool
	tls       [64]uint32
	obj       *kobj      // the thread's handle object (signalled at exit)
	queue     []msg      // posted messages
	sent      []*sentMsg // messages other threads sent to its windows
}

const yieldEvery = 20000

func (m *Machine) initSched() {
	main := &gthread{id: 1, cpu: m.CPU, wake: make(chan struct{})}
	m.CPU.Yield = m.schedule
	m.CPU.YieldEvery = yieldEvery
	m.gthreads = []*gthread{main}
	m.cur = main
	m.nextTID = 1
}

// schedule hands the baton to the next runnable thread (maybe ourselves) and
// returns when this thread runs again and is runnable.
func (m *Machine) schedule() { m.scheduleTo(nil) }

// scheduleTo is schedule, but runs prefer first if it is runnable (a thread
// woken by an event the OS would run straight away, like TWGSGate's).
func (m *Machine) scheduleTo(prefer *gthread) {
	self := m.cur
	for {
		if err := m.fatal(); err != nil {
			m.dumpThreads()
			panic(&Stop{Reason: err.Error()})
		}
		next := m.pickNext(self)
		if prefer != nil && prefer != self && prefer.runnable() {
			next = prefer
		}
		prefer = nil
		if next == nil {
			m.idleWait()
			continue
		}
		m.idleCount = 0
		if next != self {
			m.cur = next
			m.CPU = next.cpu
			next.wake <- struct{}{}
			m.park(self)
			m.cur = self
			m.CPU = self.cpu
			if err := m.fatal(); err != nil {
				panic(&Stop{Reason: err.Error()})
			}
		}
		if self.runnable() {
			self.blocked = nil
			return
		}
	}
}

// park waits for the baton. If the process ends instead (Start returned),
// it ends this goroutine: otherwise every parked thread would outlive its
// session and keep the whole guest memory reachable.
func (m *Machine) park(t *gthread) {
	select {
	case <-t.wake:
	case <-m.quit:
		runtime.Goexit()
	}
}

func (t *gthread) runnable() bool {
	return !t.done && t.suspended == 0 && (t.blocked == nil || t.blocked())
}

func (m *Machine) pickNext(self *gthread) *gthread {
	n := len(m.gthreads)
	start := 0
	for i, t := range m.gthreads {
		if t == self {
			start = i + 1
		}
	}
	for i := 0; i < n; i++ {
		t := m.gthreads[(start+i)%n]
		if t.runnable() {
			return t
		}
	}
	return nil
}

// idleWait sleeps until a timer could have fired; stops the run when the
// whole process is stuck.
func (m *Machine) idleWait() {
	m.idleCount++
	if m.idleCount > m.MaxIdle {
		m.dumpThreads()
		panic(&Stop{Reason: fmt.Sprintf("all threads blocked (idle limit %d reached)", m.MaxIdle)})
	}
	d := 50 * time.Millisecond
	for _, t := range m.timers {
		if w := time.Until(t.next); w < d {
			d = max(w, 0)
		}
	}
	time.Sleep(d)
}

func (m *Machine) dumpThreads() {
	for _, t := range m.gthreads {
		ret := t.cpu.R32(t.cpu.R[ESP])
		m.logf("thread %d: done=%v suspended=%d blocked=%v eip=%08x [%s] in-call ret=%08x [%s] steps=%d", t.id, t.done, t.suspended,
			t.blocked != nil, t.cpu.LastEIP, m.ModuleAt(t.cpu.LastEIP), ret, m.ModuleAt(ret), t.cpu.Steps)
		m.logf("    stack: %v", stackOf(t.cpu))
	}
}

// block makes the current thread wait until cond() is true or the timeout
// (ms, 0xFFFFFFFF = infinite) passes. Returns false on timeout.
func (m *Machine) block(cond func() bool, timeout uint32) bool {
	if cond() {
		return true
	}
	if timeout == 0 {
		return false
	}
	deadline := time.Now().Add(time.Duration(timeout) * time.Millisecond)
	timedOut := false
	m.cur.blocked = func() bool {
		if cond() {
			return true
		}
		if timeout != 0xFFFFFFFF && !time.Now().Before(deadline) {
			timedOut = true
			return true
		}
		return false
	}
	m.schedule()
	return !timedOut || cond()
}

// startThread creates a guest thread running start(param).
func (m *Machine) startThread(start, param uint32, suspended bool) *gthread {
	m.nextTID++
	cpu := m.CPU.Thread()
	stack := m.AllocPages(0x40000)
	teb := m.AllocPages(0x1000)
	cpu.FSBase = teb
	cpu.W32(teb, 0xFFFFFFFF)
	cpu.W32(teb+4, stack+0x40000)
	cpu.W32(teb+8, stack)
	cpu.W32(teb+0x18, teb)
	cpu.W32(teb+0x30, pebBase)
	cpu.R[ESP] = stack + 0x40000 - 16
	cpu.Push(param)
	cpu.Push(m.thunk("kernel32.dll", "ExitThread")) // returning from the thread proc exits it
	cpu.EIP = start
	t := &gthread{id: m.nextTID, cpu: cpu, wake: make(chan struct{})}
	if suspended {
		t.suspended = 1
	}
	m.gthreads = append(m.gthreads, t)
	go func() {
		m.park(t)
		err := cpu.Run(0xFFFFFFFF, 0)
		t.done = true
		if t.obj != nil {
			t.obj.signal = true
		}
		if s, ok := err.(*Stop); ok && s.Reason == "thread exit" {
			err = nil
		}
		if err != nil {
			m.logf("thread %d died at %08x [%s]: %v; stack %v", t.id, cpu.LastEIP, m.ModuleAt(cpu.LastEIP), err, stackOf(cpu))
			m.setFatal(fmt.Errorf("thread %d: %w", t.id, err))
		}
		// Pass the baton on; this goroutine ends.
		next := m.pickNext(t)
		for next == nil && m.fatal() == nil {
			m.idleWait()
			next = m.pickNext(t)
		}
		if next == nil {
			next = m.gthreads[0]
		}
		m.cur = next
		m.CPU = next.cpu
		next.wake <- struct{}{}
	}()
	return t
}

func registerSched(m *Machine) {
	k := "kernel32.dll"
	m.def(k, "CreateThread", 6, func(m *Machine, a []uint32) uint32 {
		t := m.startThread(a[2], a[3], a[4]&4 != 0)
		if a[5] != 0 {
			m.CPU.W32(a[5], t.id)
		}
		m.logf("CreateThread %d start=%08x [%s] param=%08x suspended=%d", t.id, a[2], m.ModuleAt(a[2]), a[3], t.suspended)
		o := &kobj{kind: "thread", gt: t}
		t.obj = o
		return m.newHandle(o)
	})
	m.def(k, "ExitThread", 1, func(m *Machine, a []uint32) uint32 {
		if m.cur == m.gthreads[0] {
			stopf("ExitThread on the main thread")
		}
		panic(&Stop{Reason: "thread exit"})
	})
	gt := func(m *Machine, h uint32) *gthread {
		if h == fakeThread {
			return m.cur
		}
		if o := m.obj(h); o != nil {
			return o.gt
		}
		return nil
	}
	m.def(k, "ResumeThread", 1, func(m *Machine, a []uint32) uint32 {
		t := gt(m, a[0])
		if t == nil {
			return 0xFFFFFFFF
		}
		prev := t.suspended
		if prev > 0 {
			t.suspended--
		}
		return uint32(prev)
	})
	m.def(k, "SuspendThread", 1, func(m *Machine, a []uint32) uint32 {
		t := gt(m, a[0])
		if t == nil {
			return 0xFFFFFFFF
		}
		t.suspended++
		if t == m.cur {
			m.schedule()
		}
		return uint32(t.suspended - 1)
	})
	m.def(k, "GetExitCodeThread", 2, func(m *Machine, a []uint32) uint32 {
		code := uint32(0x103) // STILL_ACTIVE
		if t := gt(m, a[0]); t != nil && t.done {
			code = 0
		}
		m.CPU.W32(a[1], code)
		return 1
	})
	m.def(k, "GetCurrentThreadId", 0, func(m *Machine, a []uint32) uint32 { return m.cur.id })
	m.def(k, "Sleep", 1, func(m *Machine, a []uint32) uint32 {
		if a[0] == 0 {
			m.schedule()
			return 0
		}
		m.block(func() bool { return false }, a[0])
		return 0
	})
	m.def(k, "TlsGetValue", 1, func(m *Machine, a []uint32) uint32 { m.lastErr = 0; return m.cur.tls[a[0]] })
	m.def(k, "TlsSetValue", 2, func(m *Machine, a []uint32) uint32 { m.cur.tls[a[0]] = a[1]; return 1 })
}

// ThreadID is the running guest thread's ID.
func (m *Machine) ThreadID() uint32 { return m.cur.id }

// SetTrace installs an instruction trace on every thread.
func (m *Machine) SetTrace(f func(*CPU, *x86asm.Inst)) {
	for _, t := range m.gthreads {
		t.cpu.Trace = f
	}
}

// stackOf walks the EBP chain (Delphi code keeps frame pointers) and
// returns the return addresses, innermost first.
func stackOf(c *CPU) []string {
	var stack []string
	bp := c.R[EBP]
	for i := 0; i < 24 && bp != 0 && c.Mapped(bp) && c.Mapped(bp+4); i++ {
		stack = append(stack, sprintf("%08x", c.R32(bp+4)))
		nbp := c.R32(bp)
		if nbp <= bp {
			break
		}
		bp = nbp
	}
	return stack
}

// Stack returns the current thread's EBP-chain return addresses, then
// any code addresses found scanning the top of the stack.
func (m *Machine) Stack() []string {
	st := stackOf(m.CPU)
	c := m.CPU
	st = append(st, "|scan:")
	for i := uint32(0); i < 64; i++ {
		a := c.R[ESP] + 4*i
		if !c.Mapped(a) {
			break
		}
		if v := c.R32(a); m.ModuleAt(v) != "?" {
			st = append(st, sprintf("%08x", v))
		}
	}
	return st
}
