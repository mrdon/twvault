package w32

import (
	"strings"
	"time"
)

func (m *Machine) def(dll, name string, n int, f func(m *Machine, a []uint32) uint32) {
	m.APIs[dll+"!"+name] = API{N: n, F: f}
}

func ret(v uint32) func(*Machine, []uint32) uint32 {
	return func(*Machine, []uint32) uint32 { return v }
}

const fakeProcess = 0xFFFFFFFF
const fakeThread = 0xFFFFFFFE

func registerKernel32(m *Machine) {
	k := "kernel32.dll"
	m.def(k, "GetModuleHandleA", 1, func(m *Machine, a []uint32) uint32 {
		if a[0] == 0 {
			return m.byBase[0].Base
		}
		name := strings.ToLower(m.CPU.CString(a[0]))
		if !strings.Contains(name, ".") {
			name += ".dll"
		}
		if mod, ok := m.Modules[name]; ok {
			return mod.Base
		}
		if m.emulated[name] || isSystemDLL(name) {
			return m.fakeModule(name)
		}
		return 0
	})
	m.def(k, "GetModuleFileNameA", 3, func(m *Machine, a []uint32) uint32 {
		path := WinGameDir + `\TW2002.EXE`
		for _, mod := range m.byBase {
			if mod.Base == a[0] || (a[0] == 0 && mod == m.byBase[0]) {
				path = WinGameDir + `\` + strings.ToUpper(mod.Name)
			}
		}
		return m.putStr(a[1], a[2], path)
	})
	m.def(k, "GetCommandLineA", 0, func(m *Machine, a []uint32) uint32 { return m.Str(m.CmdLine) })
	m.def(k, "GetStartupInfoA", 1, func(m *Machine, a []uint32) uint32 {
		for i := uint32(0); i < 68; i += 4 {
			m.CPU.W32(a[0]+i, 0)
		}
		m.CPU.W32(a[0], 68)
		return 0
	})
	m.def(k, "GetVersion", 0, ret(0x0A280105)) // Windows 2000-ish (5.1)
	m.def(k, "GetVersionExA", 1, func(m *Machine, a []uint32) uint32 {
		c := m.CPU
		c.W32(a[0]+4, 5)
		c.W32(a[0]+8, 1)
		c.W32(a[0]+12, 2600)
		c.W32(a[0]+16, 2) // VER_PLATFORM_WIN32_NT
		c.W8(a[0]+20, 0)
		return 1
	})
	m.def(k, "GetCurrentProcessId", 0, ret(1))
	m.def(k, "GetCurrentProcess", 0, ret(fakeProcess))
	m.def(k, "GetCurrentThread", 0, ret(fakeThread))
	m.def(k, "GetLastError", 0, func(m *Machine, a []uint32) uint32 { return m.lastErr })
	m.def(k, "SetLastError", 1, func(m *Machine, a []uint32) uint32 { m.lastErr = a[0]; return 0 })
	m.def(k, "TlsAlloc", 0, func(m *Machine, a []uint32) uint32 { m.tlsUsed++; return uint32(m.tlsUsed - 1) })
	m.def(k, "TlsFree", 1, ret(1))
	m.def(k, "LocalAlloc", 2, func(m *Machine, a []uint32) uint32 { return m.Alloc(a[1]) })
	m.def(k, "LocalFree", 1, ret(0))
	m.def(k, "VirtualAlloc", 4, func(m *Machine, a []uint32) uint32 {
		if a[0] != 0 && m.CPU.Mapped(a[0]) {
			return a[0] // commit inside an earlier reservation
		}
		if a[0] != 0 {
			m.CPU.Map(a[0], a[1])
			return a[0]
		}
		return m.AllocPages(a[1])
	})
	m.def(k, "VirtualFree", 3, ret(1))
	m.def(k, "VirtualQuery", 3, func(m *Machine, a []uint32) uint32 {
		c := m.CPU
		base := a[0] &^ (pageSize - 1)
		c.W32(a[1], base)
		c.W32(a[1]+4, base)
		c.W32(a[1]+8, 4)
		c.W32(a[1]+12, pageSize)
		c.W32(a[1]+16, 0x1000) // MEM_COMMIT
		c.W32(a[1]+20, 4)
		c.W32(a[1]+24, 0x20000)
		if mod := m.moduleFor(a[0]); mod != nil {
			c.W32(a[1]+4, mod.Base)
			c.W32(a[1]+24, 0x1000000) // MEM_IMAGE
		}
		return 28
	})
	m.def(k, "GetProcAddress", 2, func(m *Machine, a []uint32) uint32 {
		var fn string
		if a[1] < 0x10000 {
			fn = "#" + itoa(a[1])
		} else {
			fn = m.CPU.CString(a[1])
		}
		dll := m.nameOfModule(a[0])
		if dll == "" {
			return 0
		}
		if mod, ok := m.Modules[dll]; ok {
			if v, ok := mod.Exports[fn]; ok {
				return v
			}
			return 0
		}
		key := dll + "!" + fn
		if _, ok := m.APIs[key]; !ok {
			m.logf("GetProcAddress(%s): not emulated, returning NULL", key)
			return 0
		}
		return m.thunk(dll, fn)
	})
	loadLib := func(m *Machine, a []uint32) uint32 {
		name := strings.ToLower(m.CPU.CString(a[0]))
		name = name[strings.LastIndexAny(name, `\/`)+1:]
		if !strings.Contains(name, ".") {
			name += ".dll"
		}
		if mod, ok := m.Modules[name]; ok {
			return mod.Base
		}
		if isSystemDLL(name) {
			m.emulated[name] = true
			return m.fakeModule(name)
		}
		m.logf("LoadLibrary(%s): not available", name)
		return 0
	}
	m.def(k, "LoadLibraryA", 1, loadLib)
	m.def(k, "LoadLibraryExA", 3, loadLib)
	m.def(k, "FreeLibrary", 1, ret(1))
	m.def(k, "GetThreadLocale", 0, ret(0x409))
	m.def(k, "GetUserDefaultLCID", 0, ret(0x409))
	m.def(k, "GetSystemDefaultLCID", 0, ret(0x409))
	m.def(k, "GetACP", 0, ret(1252))
	m.def(k, "GetOEMCP", 0, ret(437))
	m.def(k, "GetCPInfo", 2, func(m *Machine, a []uint32) uint32 {
		m.CPU.W32(a[1], 1) // MaxCharSize
		for i := uint32(4); i < 20; i++ {
			m.CPU.W8(a[1]+i, 0)
		}
		return 1
	})
	m.def(k, "GetLocaleInfoA", 4, func(m *Machine, a []uint32) uint32 {
		return m.putStr(a[2], a[3], localeInfo(a[1]&0xFFFF))
	})
	m.def(k, "EnumCalendarInfoA", 4, ret(1))
	m.def(k, "InitializeCriticalSection", 1, ret(0))
	m.def(k, "DeleteCriticalSection", 1, ret(0))
	m.def(k, "EnterCriticalSection", 1, ret(0))
	m.def(k, "LeaveCriticalSection", 1, ret(0))
	m.def(k, "GetStdHandle", 1, func(m *Machine, a []uint32) uint32 { return 0x100 + a[0]&0xFF })
	m.def(k, "GetFileType", 1, ret(2)) // FILE_TYPE_CHAR
	m.def(k, "lstrlenA", 1, func(m *Machine, a []uint32) uint32 { return uint32(len(m.CPU.CString(a[0]))) })
	m.def(k, "lstrcpyA", 2, func(m *Machine, a []uint32) uint32 {
		m.CPU.WriteBytes(a[0], append([]byte(m.CPU.CString(a[1])), 0))
		return a[0]
	})
	m.def(k, "GetSystemTime", 1, func(m *Machine, a []uint32) uint32 { m.putSystemTime(a[0], time.Now().UTC()); return 0 })
	m.def(k, "GetLocalTime", 1, func(m *Machine, a []uint32) uint32 { m.putSystemTime(a[0], time.Now()); return 0 })
	m.def(k, "GetTickCount", 0, func(m *Machine, a []uint32) uint32 { return uint32(time.Now().UnixMilli()) })
	m.def(k, "QueryPerformanceFrequency", 1, func(m *Machine, a []uint32) uint32 {
		m.CPU.W32(a[0], 10000000) // 10 MHz, as Wine and NT report
		m.CPU.W32(a[0]+4, 0)
		return 1
	})
	m.def(k, "QueryPerformanceCounter", 1, func(m *Machine, a []uint32) uint32 {
		t := uint64(time.Now().UnixNano() / 100)
		m.CPU.W32(a[0], uint32(t))
		m.CPU.W32(a[0]+4, uint32(t>>32))
		return 1
	})
	m.def(k, "GetProcessAffinityMask", 3, func(m *Machine, a []uint32) uint32 {
		m.CPU.W32(a[1], 1)
		m.CPU.W32(a[2], 1)
		return 1
	})
	m.def(k, "SetThreadAffinityMask", 2, ret(1))
	m.def(k, "GlobalAddAtomA", 1, func(m *Machine, a []uint32) uint32 { m.tlsUsed++; return 0xC000 + uint32(m.tlsUsed) })
	m.def(k, "GlobalDeleteAtom", 1, ret(0))
	m.def(k, "MulDiv", 3, func(m *Machine, a []uint32) uint32 {
		if a[2] == 0 {
			return 0xFFFFFFFF
		}
		return uint32(int64(int32(a[0])) * int64(int32(a[1])) / int64(int32(a[2])))
	})
	m.def(k, "ExitProcess", 1, func(m *Machine, a []uint32) uint32 {
		panic(&Stop{Reason: sprintf("ExitProcess(%d)", a[0]), Exited: true, Code: a[0]})
	})
	m.def(k, "CompareStringA", 6, func(m *Machine, a []uint32) uint32 {
		s1 := m.strN(a[2], a[3])
		s2 := m.strN(a[4], a[5])
		if a[1]&1 != 0 { // NORM_IGNORECASE
			s1, s2 = strings.ToUpper(s1), strings.ToUpper(s2)
		}
		return uint32(strings.Compare(s1, s2) + 2)
	})
}

func registerUser32(m *Machine) {
	u := "user32.dll"
	m.def(u, "GetKeyboardType", 1, func(m *Machine, a []uint32) uint32 {
		return []uint32{4, 0, 12}[a[0]%3]
	})
	m.def(u, "GetSystemMetrics", 1, func(m *Machine, a []uint32) uint32 {
		switch a[0] {
		case 0:
			return 1024
		case 1:
			return 768
		}
		return 0
	})
	m.def(u, "MessageBoxA", 4, func(m *Machine, a []uint32) uint32 {
		stopf("MessageBox %q: %q", m.CPU.CString(a[2]), m.CPU.CString(a[1]))
		return 0
	})
	m.def(u, "CharLowerA", 1, func(m *Machine, a []uint32) uint32 { return a[0] })
}

func registerMisc(m *Machine) {
	// Winsock: the game only probes it (one socket, a failed host lookup).
	for _, ws := range []string{"wsock32.dll", "ws2_32.dll"} {
		m.def(ws, "WSAStartup", 2, func(m *Machine, a []uint32) uint32 {
			for i := uint32(0); i < 400; i += 4 {
				m.CPU.W32(a[1]+i, 0)
			}
			m.CPU.W16(a[1], 0x0101)
			m.CPU.W16(a[1]+2, 0x0202)
			return 0
		})
		m.def(ws, "WSACleanup", 0, ret(0))
		m.def(ws, "WSAGetLastError", 0, ret(11001)) // WSAHOST_NOT_FOUND
		m.def(ws, "socket", 3, ret(0x7000))
		m.def(ws, "closesocket", 1, ret(0))
		m.def(ws, "gethostbyname", 1, func(m *Machine, a []uint32) uint32 {
			// hostent for 127.0.0.1, whatever the name.
			c := m.CPU
			h := m.Alloc(16 + 8 + 8 + 4)
			addr, list, aliases := h+16, h+20, h+28
			c.WriteBytes(addr, []byte{127, 0, 0, 1})
			c.W32(list, addr)
			c.W32(h, m.Str("localhost"))
			c.W32(h+4, aliases)
			c.W16(h+8, 2)
			c.W16(h+10, 4)
			c.W32(h+12, list)
			return h
		})
		m.def(ws, "connect", 3, ret(0xFFFFFFFF))
		m.def(ws, "ioctlsocket", 3, ret(0))
		m.def(ws, "select", 5, ret(0))
		m.def(ws, "recv", 4, ret(0xFFFFFFFF))
		m.def(ws, "send", 4, ret(0xFFFFFFFF))
		m.def(ws, "htons", 1, func(m *Machine, a []uint32) uint32 { return uint32(uint16(a[0])>>8 | uint16(a[0])<<8) })
	}
	// ICMP ping (the game measures latency): every echo times out.
	for _, d := range []string{"icmp.dll", "iphlpapi.dll"} {
		m.def(d, "IcmpCreateFile", 0, ret(0x7100))
		m.def(d, "IcmpCloseHandle", 1, ret(1))
		m.def(d, "IcmpSendEcho", 8, func(m *Machine, a []uint32) uint32 {
			m.lastErr = 11010 // IP_REQ_TIMED_OUT
			return 0
		})
	}
	m.def("advapi32.dll", "RegOpenKeyExA", 5, ret(2)) // ERROR_FILE_NOT_FOUND
	m.def("advapi32.dll", "RegCloseKey", 1, ret(0))
	m.def("oleaut32.dll", "VariantClear", 1, ret(0))
	m.def("oleaut32.dll", "SysFreeString", 1, ret(0))
}

// ---- helpers ----

func (m *Machine) logf(f string, a ...any) {
	if m.Log != nil {
		m.Log.Write([]byte("  !! " + sprintf(f, a...) + "\n"))
	}
}

func (m *Machine) putStr(dst, size uint32, s string) uint32 {
	if size == 0 {
		return uint32(len(s) + 1)
	}
	if uint32(len(s)) >= size {
		s = s[:size-1]
	}
	m.CPU.WriteBytes(dst, append([]byte(s), 0))
	return uint32(len(s))
}

func (m *Machine) strN(p, n uint32) string {
	if n == 0xFFFFFFFF {
		return m.CPU.CString(p)
	}
	return string(m.CPU.ReadBytes(p, int(n)))
}

func (m *Machine) putSystemTime(p uint32, t time.Time) {
	c := m.CPU
	for i, v := range []int{t.Year(), int(t.Month()), int(t.Weekday()), t.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond() / 1e6} {
		c.W16(p+uint32(2*i), uint16(v))
	}
}

func (m *Machine) moduleFor(a uint32) *Module {
	for _, mod := range m.byBase {
		if a >= mod.Base && a < mod.Base+mod.Size {
			return mod
		}
	}
	return nil
}

// fakeModule returns a stable handle for a system DLL that has no image;
// per Machine, so concurrent sessions don't share (or race on) the table.
func (m *Machine) fakeModule(name string) uint32 {
	for a, n := range m.fakeMods {
		if n == name {
			return a
		}
	}
	if m.fakeMods == nil {
		m.fakeMods = map[uint32]string{}
	}
	a := uint32(0x7E000000 + 0x10000*len(m.fakeMods))
	m.fakeMods[a] = name
	return a
}

func (m *Machine) nameOfModule(h uint32) string {
	for _, mod := range m.byBase {
		if mod.Base == h {
			return mod.Name
		}
	}
	return m.fakeMods[h]
}

func isSystemDLL(n string) bool {
	switch n {
	case "kernel32.dll", "user32.dll", "gdi32.dll", "advapi32.dll", "oleaut32.dll", "ole32.dll", "version.dll",
		"wsock32.dll", "ws2_32.dll", "comctl32.dll", "comdlg32.dll", "shell32.dll", "winmm.dll", "iphlpapi.dll",
		"icmp.dll", "mpr.dll", "oledlg.dll", "winspool.drv", "imm32.dll", "ntdll.dll", "shfolder.dll":
		return true
	}
	return false
}

func localeInfo(t uint32) string {
	switch t {
	case 0x14: // LOCALE_SCURRENCY
		return "$"
	case 0x1B, 0x1C: // LOCALE_ICURRENCY / INEGCURR
		return "0"
	case 0x19: // LOCALE_ICURRDIGITS
		return "2"
	case 0x0F, 0x16: // LOCALE_STHOUSAND / SMONTHOUSANDSEP
		return ","
	case 0x0E, 0x15: // LOCALE_SDECIMAL
		return "."
	case 0x1D: // LOCALE_SDATE
		return "/"
	case 0x1E: // LOCALE_STIME
		return ":"
	case 0x1F: // LOCALE_SSHORTDATE
		return "M/d/yyyy"
	case 0x20: // LOCALE_SLONGDATE
		return "dddd, MMMM dd, yyyy"
	case 0x28:
		return "AM"
	case 0x29:
		return "PM"
	case 0x23, 0x25: // ITIME, ITLZERO
		return "0"
	case 0x1009, 0x100C:
		return "1"
	}
	if t >= 0x38 && t <= 0x43 { // SMONTHNAME1..12
		return time.Month(t - 0x37).String()
	}
	if t >= 0x44 && t <= 0x4F {
		return time.Month(t - 0x43).String()[:3]
	}
	if t >= 0x2A && t <= 0x30 { // SDAYNAME1(Mon)..7
		return time.Weekday((t - 0x2A + 1) % 7).String()
	}
	if t >= 0x31 && t <= 0x37 {
		return time.Weekday((t - 0x31 + 1) % 7).String()[:3]
	}
	return ""
}
