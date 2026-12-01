package w32

import "os"

// Kernel objects: events, mutexes (owned, recursive), semaphores and file
// mappings. Waits block the calling guest thread through the scheduler
// (sched.go); signalling an object switches straight to a thread it wakes.

type kobj struct {
	kind    string
	name    string
	manual  bool
	signal  bool
	count   int32
	mapSize uint32
	mapAddr uint32
	gt      *gthread
	mapPath string   // file behind a mapping ("" = paging file)
	owner   *gthread // mutex owner (nil = free)
	depth   int      // mutex recursion count
	file    *fileObj
	find    *findObj
}

func (m *Machine) newHandle(o *kobj) uint32 {
	if o.name != "" {
		m.logf("named %s %q", o.kind, o.name)
	}
	if m.handles == nil {
		m.handles = map[uint32]*kobj{}
		m.nextHandle = 0x1000
	}
	if o.name != "" {
		for h, x := range m.handles {
			if x.name == o.name && x.kind == o.kind {
				m.lastErr = 183 // ERROR_ALREADY_EXISTS
				return h
			}
		}
	}
	m.lastErr = 0
	m.nextHandle += 4
	m.handles[m.nextHandle] = o
	return m.nextHandle
}

func (m *Machine) obj(h uint32) *kobj { return m.handles[h] }

func registerObjects(m *Machine) {
	k := "kernel32.dll"
	m.def(k, "CreateEventA", 4, func(m *Machine, a []uint32) uint32 {
		return m.newHandle(&kobj{kind: "event", manual: a[1] != 0, signal: a[2] != 0, name: m.CPU.CString(a[3])})
	})
	m.def(k, "SetEvent", 1, func(m *Machine, a []uint32) uint32 {
		if o := m.obj(a[0]); o != nil {
			o.signal = true
			m.wakeWaiter()
		}
		return 1
	})
	m.def(k, "ResetEvent", 1, func(m *Machine, a []uint32) uint32 {
		if o := m.obj(a[0]); o != nil {
			o.signal = false
		}
		return 1
	})
	m.def(k, "CreateMutexA", 3, func(m *Machine, a []uint32) uint32 {
		o := &kobj{kind: "mutex", name: m.CPU.CString(a[2])}
		if a[1] != 0 {
			o.owner, o.depth = m.cur, 1
		}
		return m.newHandle(o)
	})
	m.def(k, "ReleaseMutex", 1, func(m *Machine, a []uint32) uint32 {
		o := m.obj(a[0])
		if o == nil || o.owner != m.cur {
			m.lastErr = 288 // ERROR_NOT_OWNER
			return 0
		}
		o.depth--
		if o.depth == 0 {
			o.owner = nil
			m.wakeWaiter()
		}
		return 1
	})
	m.def(k, "OpenSemaphoreA", 3, func(m *Machine, a []uint32) uint32 {
		name := m.CPU.CString(a[2])
		for h, o := range m.handles {
			if o.kind == "semaphore" && o.name == name {
				return h
			}
		}
		m.lastErr = 2
		return 0
	})
	m.def(k, "ReleaseSemaphore", 3, ret(1))
	m.def(k, "DuplicateHandle", 7, func(m *Machine, a []uint32) uint32 {
		if a[3] != 0 {
			m.CPU.W32(a[3], a[1])
		}
		return 1
	})
	m.def(k, "WaitForSingleObject", 2, func(m *Machine, a []uint32) uint32 {
		return m.wait(a[0], a[1])
	})
	m.def(k, "WaitForMultipleObjects", 4, func(m *Machine, a []uint32) uint32 {
		return m.waitMany(a[0], a[1], a[2] != 0, a[3])
	})
	m.def(k, "CreateFileMappingA", 6, func(m *Machine, a []uint32) uint32 {
		name := m.CPU.CString(a[5])
		o := &kobj{kind: "mapping", name: name, mapSize: a[4]}
		if a[0] != 0xFFFFFFFF {
			fo := m.fileOf(a[0])
			if fo == nil {
				m.lastErr = 6
				return 0
			}
			o.mapPath = fo.path
			if o.mapSize == 0 {
				if st, err := fo.f.Stat(); err == nil {
					o.mapSize = uint32(st.Size())
				}
			}
		}
		return m.newHandle(o)
	})
	m.def(k, "MapViewOfFile", 5, func(m *Machine, a []uint32) uint32 {
		o := m.obj(a[0])
		if o == nil || o.kind != "mapping" {
			m.lastErr = 6
			return 0
		}
		if o.mapAddr == 0 {
			// One view per mapping (all the game needs): the whole object.
			o.mapAddr = m.AllocPages(max(o.mapSize, pageSize))
			if o.mapPath != "" {
				data, err := os.ReadFile(o.mapPath)
				if err != nil {
					m.lastErr = winErr(err)
					return 0
				}
				m.CPU.WriteBytes(o.mapAddr, data[:min(len(data), int(o.mapSize))])
			}
			m.views = append(m.views, o)
		}
		return o.mapAddr + a[3]
	})
	m.def(k, "UnmapViewOfFile", 1, func(m *Machine, a []uint32) uint32 {
		for _, o := range m.views {
			if a[0] >= o.mapAddr && a[0] < o.mapAddr+max(o.mapSize, 1) {
				m.flushView(o)
			}
		}
		return 1
	})
	m.def(k, "FlushViewOfFile", 2, func(m *Machine, a []uint32) uint32 {
		for _, o := range m.views {
			if a[0] >= o.mapAddr && a[0] < o.mapAddr+max(o.mapSize, 1) {
				m.flushView(o)
			}
		}
		return 1
	})
	m.def(k, "SetThreadPriority", 2, ret(1))
	m.def(k, "OpenProcess", 3, ret(fakeProcess))
	m.def(k, "SetProcessWorkingSetSize", 3, ret(1))
}

// signaledFor reports whether thread t could acquire o now.
func (m *Machine) signaledFor(o *kobj, t *gthread) bool {
	if o.kind == "mutex" {
		return o.owner == nil || o.owner == t
	}
	return o.signal
}

// acquire completes a successful wait by t on o.
func (m *Machine) acquire(o *kobj, t *gthread) {
	switch {
	case o.kind == "mutex":
		o.owner = t
		o.depth++
	case o.kind == "event" && !o.manual:
		o.signal = false
	}
}

// wakeWaiter switches to a blocked thread that just became runnable, as
// Windows (several cores, wake-up boosts) would run it straight away.
func (m *Machine) wakeWaiter() {
	for _, t := range m.gthreads {
		if t != m.cur && t.blocked != nil && t.runnable() {
			m.scheduleTo(t)
			return
		}
	}
}

func (m *Machine) wait(h, timeout uint32) uint32 {
	if h == fakeProcess || h == fakeThread {
		return 0x102
	}
	o := m.obj(h)
	if o == nil {
		m.lastErr = 6
		return 0xFFFFFFFF
	}
	self := m.cur
	if !m.block(func() bool { return m.signaledFor(o, self) }, timeout) {
		return 0x102 // WAIT_TIMEOUT
	}
	m.acquire(o, self)
	return 0
}

// waitMany is WaitForMultipleObjects over a guest array of n handles.
func (m *Machine) waitMany(n, arr uint32, all bool, timeout uint32) uint32 {
	objs := make([]*kobj, n)
	for i := range objs {
		objs[i] = m.obj(m.CPU.R32(arr + 4*uint32(i)))
		if objs[i] == nil {
			m.lastErr = 6
			return 0xFFFFFFFF
		}
	}
	hit := -1
	self := m.cur
	cond := func() bool {
		if all {
			for _, o := range objs {
				if !m.signaledFor(o, self) {
					return false
				}
			}
			hit = 0
			return true
		}
		for i, o := range objs {
			if m.signaledFor(o, self) {
				hit = i
				return true
			}
		}
		return false
	}
	if !m.block(cond, timeout) {
		return 0x102
	}
	if all {
		for _, o := range objs {
			m.acquire(o, self)
		}
	} else {
		m.acquire(objs[hit], self)
	}
	return uint32(hit)
}

// flushView writes a file-backed view back to its file.
func (m *Machine) flushView(o *kobj) {
	if o.mapPath == "" || o.mapAddr == 0 {
		return
	}
	if err := os.WriteFile(o.mapPath, m.CPU.ReadBytes(o.mapAddr, int(o.mapSize)), 0o644); err != nil {
		m.logf("flush %s: %v", o.mapPath, err)
	}
}

// FlushViews writes every file-backed view back (at exit).
func (m *Machine) FlushViews() {
	for _, o := range m.views {
		m.flushView(o)
	}
}
