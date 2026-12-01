package w32

import (
	"strings"
	"time"
)

// Invisible windows: enough of user32/gdi32 for VCL's hidden application
// window, its message loop and timers. Window procedures are guest code.

type wndClass struct {
	proc  uint32
	extra uint32
}

type window struct {
	owner *gthread // the thread that created it: its messages run there
	class string
	proc  uint32
	longs map[int32]uint32
	props map[string]uint32
}

type msg struct{ hwnd, msg, w, l uint32 }

// sentMsg is a SendMessage to a window of another thread: the sender waits
// while the owner runs the window procedure inside its message calls.
type sentMsg struct {
	hwnd, msg, w, l uint32
	result          uint32
	done            bool
}

type timer struct {
	owner          *gthread
	hwnd, id, proc uint32
	period         time.Duration
	next           time.Time
}

const (
	wmCreate   = 0x0001
	wmNCCreate = 0x0081
	wmTimer    = 0x0113
	wmQuit     = 0x0012
)

func (m *Machine) atomOrName(p uint32) string {
	if p < 0x10000 {
		return "#" + itoa(p)
	}
	return strings.ToLower(m.CPU.CString(p))
}

// sendMsg calls a window's procedure with a message (guest call).
func (m *Machine) sendMsg(hwnd, message, w, l uint32) uint32 {
	win := m.windows[hwnd]
	if win == nil || win.proc == 0 {
		return 0
	}
	r, err := m.CallGuest(win.proc, 0, hwnd, message, w, l)
	if err != nil {
		panic(err)
	}
	return r
}

func registerGUI(m *Machine) {
	m.classes = map[string]*wndClass{}
	m.windows = map[uint32]*window{}
	u := "user32.dll"
	g := "gdi32.dll"
	m.def(u, "RegisterClassA", 1, func(m *Machine, a []uint32) uint32 {
		c := m.CPU
		name := m.atomOrName(c.R32(a[0] + 36))
		m.classes[name] = &wndClass{proc: c.R32(a[0] + 4), extra: c.R32(a[0] + 12)}
		m.logf("RegisterClass %q proc=%08x", name, c.R32(a[0]+4))
		return 0xC000 + uint32(len(m.classes))
	})
	m.def(u, "UnregisterClassA", 2, func(m *Machine, a []uint32) uint32 { delete(m.classes, m.atomOrName(a[0])); return 1 })
	m.def(u, "GetClassInfoA", 3, func(m *Machine, a []uint32) uint32 {
		cl, ok := m.classes[m.atomOrName(a[1])]
		if !ok {
			m.lastErr = 1411
			return 0
		}
		for i := uint32(0); i < 40; i += 4 {
			m.CPU.W32(a[2]+i, 0)
		}
		m.CPU.W32(a[2]+4, cl.proc)
		return 1
	})
	m.def(u, "CreateWindowExA", 12, func(m *Machine, a []uint32) uint32 {
		name := m.atomOrName(a[1])
		cl, ok := m.classes[name]
		if !ok {
			m.logf("CreateWindowEx: unknown class %q", name)
			return 0
		}
		m.nextHwnd += 4
		h := 0x20000 + m.nextHwnd
		m.windows[h] = &window{owner: m.cur, class: name, proc: cl.proc, longs: map[int32]uint32{}, props: map[string]uint32{}}
		// CREATESTRUCTA
		cs := m.Alloc(48)
		c := m.CPU
		for i, v := range []uint32{a[11], a[10], a[9], a[8], a[7], a[6], a[5], a[4], a[3], a[2], a[1], a[0]} {
			c.W32(cs+uint32(4*i), v)
		}
		m.logf("CreateWindowEx class=%q -> %08x", name, h)
		if m.sendMsg(h, wmNCCreate, 0, cs) == 0 {
			m.logf("WM_NCCREATE returned 0")
		}
		m.sendMsg(h, wmCreate, 0, cs)
		return h
	})
	m.def(u, "DestroyWindow", 1, func(m *Machine, a []uint32) uint32 { delete(m.windows, a[0]); return 1 })
	m.def(u, "IsWindow", 1, func(m *Machine, a []uint32) uint32 { return b2u(m.windows[a[0]] != nil) })
	m.def(u, "DefWindowProcA", 4, func(m *Machine, a []uint32) uint32 {
		if a[1] == wmNCCreate {
			return 1
		}
		return 0
	})
	m.def(u, "CallWindowProcA", 5, func(m *Machine, a []uint32) uint32 {
		if a[0] == 0 {
			return 0
		}
		r, err := m.CallGuest(a[0], 0, a[1], a[2], a[3], a[4])
		if err != nil {
			panic(err)
		}
		return r
	})
	m.def(u, "SendMessageA", 4, func(m *Machine, a []uint32) uint32 {
		win := m.windows[a[0]]
		if win == nil || win.owner == nil || win.owner == m.cur {
			return m.sendMsg(a[0], a[1], a[2], a[3])
		}
		sm := &sentMsg{hwnd: a[0], msg: a[1], w: a[2], l: a[3]}
		win.owner.sent = append(win.owner.sent, sm)
		m.block(func() bool { return sm.done }, 0xFFFFFFFF)
		return sm.result
	})
	m.def(u, "PostMessageA", 4, func(m *Machine, a []uint32) uint32 {
		t := m.cur
		if win := m.windows[a[0]]; win != nil && win.owner != nil {
			t = win.owner
		}
		t.queue = append(t.queue, msg{a[0], a[1], a[2], a[3]})
		return 1
	})
	m.def(u, "PostQuitMessage", 1, func(m *Machine, a []uint32) uint32 {
		m.cur.queue = append(m.cur.queue, msg{0, wmQuit, a[0], 0})
		return 0
	})
	getMsg := func(m *Machine, out uint32, remove bool) bool {
		t := m.cur
		m.pumpSent(t)
		m.fireTimers(t)
		if len(t.queue) == 0 {
			return false
		}
		q := t.queue[0]
		if remove {
			t.queue = t.queue[1:]
		}
		for i, v := range []uint32{q.hwnd, q.msg, q.w, q.l, 0, 0, 0} {
			m.CPU.W32(out+uint32(4*i), v)
		}
		return true
	}
	m.def(u, "PeekMessageA", 5, func(m *Machine, a []uint32) uint32 { return b2u(getMsg(m, a[0], a[4]&1 != 0)) })
	m.def(u, "GetMessageA", 4, func(m *Machine, a []uint32) uint32 {
		m.waitMsg(0xFFFFFFFF)
		getMsg(m, a[0], true)
		return b2u(m.CPU.R32(a[0]+4) != wmQuit)
	})
	m.def(u, "WaitMessage", 0, func(m *Machine, a []uint32) uint32 {
		m.waitMsg(0xFFFFFFFF)
		return 1
	})
	m.def(u, "MsgWaitForMultipleObjects", 5, func(m *Machine, a []uint32) uint32 {
		if a[0] > 0 {
			if r := m.waitMany(a[0], a[1], a[2] != 0, 0); r != 0x102 {
				return r
			}
		}
		if !m.waitMsg(a[3]) {
			return 0x102
		}
		return a[0]
	})
	m.def(u, "TranslateMessage", 1, ret(0))
	m.def(u, "DispatchMessageA", 1, func(m *Machine, a []uint32) uint32 {
		c := m.CPU
		h, ms, w, l := c.R32(a[0]), c.R32(a[0]+4), c.R32(a[0]+8), c.R32(a[0]+12)
		if ms == wmTimer && l != 0 {
			r, err := m.CallGuest(l, 0, h, ms, w, uint32(time.Now().UnixMilli()))
			if err != nil {
				panic(err)
			}
			return r
		}
		return m.sendMsg(h, ms, w, l)
	})
	m.def(u, "SetTimer", 4, func(m *Machine, a []uint32) uint32 {
		d := time.Duration(max(a[2], 10)) * time.Millisecond
		id := a[1]
		if a[0] == 0 {
			m.nextHwnd++
			id = m.nextHwnd
		}
		owner := m.cur
		if win := m.windows[a[0]]; win != nil && win.owner != nil {
			owner = win.owner
		}
		m.timers = append(m.timers, &timer{owner: owner, hwnd: a[0], id: id, proc: a[3], period: d, next: time.Now().Add(d)})
		return id
	})
	m.def(u, "KillTimer", 2, func(m *Machine, a []uint32) uint32 {
		for i, t := range m.timers {
			if t.hwnd == a[0] && t.id == a[1] {
				m.timers = append(m.timers[:i], m.timers[i+1:]...)
				return 1
			}
		}
		return 0
	})
	m.def(u, "GetWindowLongA", 2, func(m *Machine, a []uint32) uint32 {
		w := m.windows[a[0]]
		if w == nil {
			return 0
		}
		if int32(a[1]) == -4 {
			return w.proc
		}
		return w.longs[int32(a[1])]
	})
	m.def(u, "SetWindowLongA", 3, func(m *Machine, a []uint32) uint32 {
		w := m.windows[a[0]]
		if w == nil {
			return 0
		}
		if int32(a[1]) == -4 {
			old := w.proc
			w.proc = a[2]
			return old
		}
		old := w.longs[int32(a[1])]
		w.longs[int32(a[1])] = a[2]
		return old
	})
	prop := func(m *Machine, h, name uint32) (*window, string) { return m.windows[h], m.atomOrName(name) }
	m.def(u, "GetPropA", 2, func(m *Machine, a []uint32) uint32 {
		if w, n := prop(m, a[0], a[1]); w != nil {
			return w.props[n]
		}
		return 0
	})
	m.def(u, "SetPropA", 3, func(m *Machine, a []uint32) uint32 {
		if w, n := prop(m, a[0], a[1]); w != nil {
			w.props[n] = a[2]
			return 1
		}
		return 0
	})
	m.def(u, "RemovePropA", 2, func(m *Machine, a []uint32) uint32 {
		if w, n := prop(m, a[0], a[1]); w != nil {
			v := w.props[n]
			delete(w.props, n)
			return v
		}
		return 0
	})
	rect := func(m *Machine, p uint32, l, t, r, b uint32) {
		for i, v := range []uint32{l, t, r, b} {
			m.CPU.W32(p+uint32(4*i), v)
		}
	}
	m.def(u, "GetClientRect", 2, func(m *Machine, a []uint32) uint32 { rect(m, a[1], 0, 0, 640, 480); return 1 })
	m.def(u, "GetWindowRect", 2, func(m *Machine, a []uint32) uint32 { rect(m, a[1], 0, 0, 640, 480); return 1 })
	m.def(u, "InflateRect", 3, func(m *Machine, a []uint32) uint32 {
		c := m.CPU
		rect(m, a[0], c.R32(a[0])-a[1], c.R32(a[0]+4)-a[2], c.R32(a[0]+8)+a[1], c.R32(a[0]+12)+a[2])
		return 1
	})
	m.def(u, "SystemParametersInfoA", 4, func(m *Machine, a []uint32) uint32 {
		switch a[0] {
		case 0x30: // SPI_GETWORKAREA
			rect(m, a[2], 0, 0, 1024, 768)
		case 0x29: // SPI_GETNONCLIENTMETRICS: leave zeroed except size
		}
		return 1
	})
	m.def(u, "GetParent", 1, ret(0))
	m.def(u, "GetCapture", 0, ret(0))
	m.def(u, "IsIconic", 1, ret(0))
	m.def(u, "IsWindowVisible", 1, ret(0))
	m.def(u, "GetCursorPos", 1, func(m *Machine, a []uint32) uint32 { m.CPU.W32(a[0], 0); m.CPU.W32(a[0]+4, 0); return 1 })
	m.def(u, "WindowFromPoint", 2, ret(0))
	m.def(u, "GetSysColor", 1, ret(0xC0C0C0))
	m.def(u, "LoadCursorA", 2, func(m *Machine, a []uint32) uint32 { return 0x30000 + a[1]&0xFFFF })
	m.def(u, "LoadIconA", 2, func(m *Machine, a []uint32) uint32 { return 0x31000 + a[1]&0xFFFF })
	m.def(u, "DestroyCursor", 1, ret(1))
	m.def(u, "DestroyIcon", 1, ret(1))
	m.def(u, "GetDC", 1, ret(0x40000))
	m.def(u, "ReleaseDC", 2, ret(1))
	m.def(u, "EnumDisplayMonitors", 4, ret(1))
	m.def(u, "GetKeyboardLayout", 1, ret(0x04090409))
	m.def(u, "GetKeyboardLayoutList", 2, func(m *Machine, a []uint32) uint32 {
		if a[0] > 0 && a[1] != 0 {
			m.CPU.W32(a[1], 0x04090409)
		}
		return 1
	})
	m.def(u, "RegisterClipboardFormatA", 1, func(m *Machine, a []uint32) uint32 { m.nextAtom++; return 0xC100 + m.nextAtom })
	m.def(u, "RegisterWindowMessageA", 1, func(m *Machine, a []uint32) uint32 { m.nextAtom++; return 0xC100 + m.nextAtom })
	m.def(u, "SetWindowPos", 7, ret(1))
	m.def(u, "SetMenu", 2, ret(1))
	m.def(u, "ShowWindow", 2, ret(0))
	m.def(u, "OemToCharA", 2, func(m *Machine, a []uint32) uint32 {
		m.CPU.WriteBytes(a[1], append([]byte(m.CPU.CString(a[0])), 0))
		return 1
	})
	m.def(u, "CharUpperBuffA", 2, func(m *Machine, a []uint32) uint32 {
		b := []byte(strings.ToUpper(string(m.CPU.ReadBytes(a[0], int(a[1])))))
		m.CPU.WriteBytes(a[0], b)
		return a[1]
	})
	m.def(u, "CharLowerBuffA", 2, func(m *Machine, a []uint32) uint32 {
		b := []byte(strings.ToLower(string(m.CPU.ReadBytes(a[0], int(a[1])))))
		m.CPU.WriteBytes(a[0], b)
		return a[1]
	})

	gdiObj := func(m *Machine, a []uint32) uint32 { m.nextAtom++; return 0x50000 + m.nextAtom }
	m.def(g, "GetStockObject", 1, func(m *Machine, a []uint32) uint32 { return 0x60000 + a[0] })
	m.def(g, "CreateFontIndirectA", 1, gdiObj)
	m.def(g, "CreatePalette", 1, gdiObj)
	m.def(g, "CreateSolidBrush", 1, gdiObj)
	m.def(g, "CreatePenIndirect", 1, gdiObj)
	m.def(g, "SelectObject", 2, ret(0x6000D))
	m.def(g, "DeleteObject", 1, ret(1))
	m.def(g, "GetObjectA", 3, func(m *Machine, a []uint32) uint32 {
		for i := uint32(0); i < a[1]; i++ {
			m.CPU.W8(a[2]+i, 0)
		}
		if a[1] >= 4 {
			m.CPU.W32(a[2], 0xFFFFFFF3) // lfHeight -13
		}
		return a[1]
	})
	m.def(g, "GetDeviceCaps", 2, func(m *Machine, a []uint32) uint32 {
		switch a[1] {
		case 12: // BITSPIXEL
			return 32
		case 14: // PLANES
			return 1
		case 88, 90: // LOGPIXELSX/Y
			return 96
		case 24: // NUMCOLORS
			return 0xFFFFFFFF
		case 104: // SIZEPALETTE
			return 0
		}
		return 0
	})
	m.def(g, "EnumFontFamiliesExA", 5, ret(1))
	m.def(g, "GetTextExtentPointA", 4, func(m *Machine, a []uint32) uint32 {
		m.CPU.W32(a[3], 8*a[2])
		m.CPU.W32(a[3]+4, 16)
		return 1
	})
	m.def(g, "GetCurrentPositionEx", 2, func(m *Machine, a []uint32) uint32 { m.CPU.W32(a[1], 0); m.CPU.W32(a[1]+4, 0); return 1 })
	m.def(g, "MoveToEx", 4, ret(1))
	m.def(g, "SetTextColor", 2, ret(0))
	m.def(g, "SetBkColor", 2, ret(0xFFFFFF))
	m.def(g, "GetTextMetricsA", 2, func(m *Machine, a []uint32) uint32 {
		for i := uint32(0); i < 56; i++ {
			m.CPU.W8(a[1]+i, 0)
		}
		m.CPU.W32(a[1], 16)
		m.CPU.W32(a[1]+20, 8)
		return 1
	})
	cc := "comctl32.dll"
	m.def(cc, "InitializeFlatSB", 1, ret(1))
	m.def(cc, "FlatSB_SetScrollInfo", 4, ret(0))
	m.def(cc, "FlatSB_SetScrollProp", 4, ret(1))
	m.def(cc, "InitCommonControls", 0, ret(0))
}

// fireTimers queues WM_TIMER for th's due timers.
func (m *Machine) fireTimers(th *gthread) {
	now := time.Now()
	for _, t := range m.timers {
		if t.owner == th && !now.Before(t.next) {
			t.next = now.Add(t.period)
			th.queue = append(th.queue, msg{t.hwnd, wmTimer, t.id, t.proc})
		}
	}
}

// pumpSent runs messages other threads sent to th's windows (on th).
func (m *Machine) pumpSent(th *gthread) {
	for len(th.sent) > 0 {
		sm := th.sent[0]
		th.sent = th.sent[1:]
		sm.result = m.sendMsg(sm.hwnd, sm.msg, sm.w, sm.l)
		sm.done = true
		m.wakeWaiter() // the reply wakes the sender at once, as on Windows
	}
}

// waitMsg waits until the current thread has a queued message, handling
// sent messages meanwhile; false on timeout.
func (m *Machine) waitMsg(timeout uint32) bool {
	th := m.cur
	for {
		m.pumpSent(th)
		m.fireTimers(th)
		if len(th.queue) > 0 {
			return true
		}
		if !m.block(func() bool {
			m.fireTimers(th)
			return len(th.queue) > 0 || len(th.sent) > 0
		}, timeout) {
			return false
		}
	}
}

func b2u(b bool) uint32 {
	if b {
		return 1
	}
	return 0
}
