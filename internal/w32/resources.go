package w32

import (
	"strings"
	"unicode/utf16"
)

// PE resources: FindResource/LoadResource/LoadString and version info.

const (
	rtString  = 6
	rtVersion = 16
)

// resID is a resource type or name: an integer ID or an upper-case name.
type resID struct {
	id   uint32
	name string
}

func (m *Machine) resArg(p uint32) resID {
	if p < 0x10000 {
		return resID{id: p}
	}
	s := m.CPU.CString(p)
	if strings.HasPrefix(s, "#") {
		var n uint32
		for _, ch := range s[1:] {
			n = n*10 + uint32(ch-'0')
		}
		return resID{id: n}
	}
	return resID{name: strings.ToUpper(s)}
}

func (m *Machine) resDir(mod *Module) uint32 {
	c := m.CPU
	// e_lfanew -> optional header data directory 2 (resources).
	pe := mod.Base + c.R32(mod.Base+0x3C)
	rva := c.R32(pe + 24 + 96 + 2*8)
	if rva == 0 {
		return 0
	}
	return mod.Base + rva
}

// resEntry finds a child of a resource directory; any=true takes the first.
func (m *Machine) resEntry(root, dir uint32, want resID, any bool) (uint32, bool) {
	c := m.CPU
	n := uint32(c.R16(dir+12)) + uint32(c.R16(dir+14))
	for i := uint32(0); i < n; i++ {
		e := dir + 16 + 8*i
		nameField, off := c.R32(e), c.R32(e+4)
		match := any
		if !any {
			if nameField&0x80000000 != 0 {
				s := root + nameField&0x7FFFFFFF
				l := uint32(c.R16(s))
				u := make([]uint16, l)
				for j := range u {
					u[j] = c.R16(s + 2 + 2*uint32(j))
				}
				match = want.name != "" && strings.ToUpper(string(utf16.Decode(u))) == want.name
			} else {
				match = want.name == "" && nameField == want.id
			}
		}
		if match {
			return off, true
		}
	}
	return 0, false
}

// FindRes returns the address and size of resource (typ, name) in mod.
func (m *Machine) FindRes(mod *Module, typ, name resID) (uint32, uint32, bool) {
	root := m.resDir(mod)
	if root == 0 {
		return 0, 0, false
	}
	off, ok := m.resEntry(root, root, typ, false)
	if !ok || off&0x80000000 == 0 {
		return 0, 0, false
	}
	off, ok = m.resEntry(root, root+off&0x7FFFFFFF, name, false)
	if !ok || off&0x80000000 == 0 {
		return 0, 0, false
	}
	off, ok = m.resEntry(root, root+off&0x7FFFFFFF, resID{}, true) // first language
	if !ok {
		return 0, 0, false
	}
	data := root + off
	return mod.Base + m.CPU.R32(data), m.CPU.R32(data + 4), true
}

func (m *Machine) modByHandle(h uint32) *Module {
	if h == 0 {
		return m.byBase[0]
	}
	for _, mod := range m.byBase {
		if mod.Base == h {
			return mod
		}
	}
	return nil
}

func (m *Machine) modByPath(p string) *Module {
	name := strings.ToLower(p[strings.LastIndexAny(p, `\/`)+1:])
	return m.Modules[name]
}

func registerResources(m *Machine) {
	k := "kernel32.dll"
	// Resource handles are the data entry's address; we hand out the data address directly.
	m.def(k, "FindResourceA", 3, func(m *Machine, a []uint32) uint32 {
		mod := m.modByHandle(a[0])
		if mod == nil {
			return 0
		}
		addr, size, ok := m.FindRes(mod, m.resArg(a[2]), m.resArg(a[1]))
		if !ok {
			return 0
		}
		m.resSizes[addr] = size
		return addr
	})
	m.def(k, "LoadResource", 2, func(m *Machine, a []uint32) uint32 { return a[1] })
	m.def(k, "LockResource", 1, func(m *Machine, a []uint32) uint32 { return a[0] })
	m.def(k, "SizeofResource", 2, func(m *Machine, a []uint32) uint32 { return m.resSizes[a[1]] })
	m.def(k, "FreeResource", 1, ret(0))
	m.def("user32.dll", "LoadStringA", 4, func(m *Machine, a []uint32) uint32 {
		mod := m.modByHandle(a[0])
		if mod == nil {
			return 0
		}
		addr, _, ok := m.FindRes(mod, resID{id: rtString}, resID{id: a[1]/16 + 1})
		if !ok {
			return 0
		}
		c := m.CPU
		for i := uint32(0); i < a[1]%16; i++ {
			addr += 2 + 2*uint32(c.R16(addr))
		}
		l := uint32(c.R16(addr))
		u := make([]uint16, l)
		for j := range u {
			u[j] = c.R16(addr + 2 + 2*uint32(j))
		}
		return m.putStr(a[2], a[3], string(utf16.Decode(u)))
	})
	v := "version.dll"
	m.def(v, "GetFileVersionInfoSizeA", 2, func(m *Machine, a []uint32) uint32 {
		mod := m.modByPath(m.CPU.CString(a[0]))
		if mod == nil {
			return 0
		}
		_, size, ok := m.FindRes(mod, resID{id: rtVersion}, resID{id: 1})
		if !ok {
			return 0
		}
		return size
	})
	m.def(v, "GetFileVersionInfoA", 4, func(m *Machine, a []uint32) uint32 {
		mod := m.modByPath(m.CPU.CString(a[0]))
		if mod == nil {
			return 0
		}
		addr, size, ok := m.FindRes(mod, resID{id: rtVersion}, resID{id: 1})
		if !ok {
			return 0
		}
		m.CPU.WriteBytes(a[3], m.CPU.ReadBytes(addr, int(min(size, a[2]))))
		return 1
	})
	m.def(v, "VerQueryValueA", 4, func(m *Machine, a []uint32) uint32 {
		path := strings.Trim(m.CPU.CString(a[1]), `\`)
		var parts []string
		if path != "" {
			parts = strings.Split(path, `\`)
		}
		p, l, ok := m.verFind(a[0], parts)
		if !ok {
			return 0
		}
		m.CPU.W32(a[2], p)
		m.CPU.W32(a[3], l)
		return 1
	})
}

// verFind walks a VS_VERSIONINFO tree (ANSI-or-Unicode keys) to a value.
func (m *Machine) verFind(block uint32, path []string) (uint32, uint32, bool) {
	c := m.CPU
	node := block
	for depth := 0; ; depth++ {
		length, valLen, typ := uint32(c.R16(node)), uint32(c.R16(node+2)), c.R16(node+4)
		keyEnd := node + 6
		for c.R16(keyEnd) != 0 {
			keyEnd += 2
		}
		val := (keyEnd + 2 + 3) &^ 3
		if len(path) == 0 {
			if typ == 1 { // text: length in WCHARs
				valLen *= 2
			}
			return val, valLen, true
		}
		child := (val + valLen + 3) &^ 3
		if typ == 1 {
			child = (val + valLen*2 + 3) &^ 3
		}
		found := false
		for child < node+length {
			cl := uint32(c.R16(child))
			if cl == 0 {
				break
			}
			var key []uint16
			for k := child + 6; c.R16(k) != 0; k += 2 {
				key = append(key, c.R16(k))
			}
			if strings.EqualFold(string(utf16.Decode(key)), path[0]) {
				node, path, found = child, path[1:], true
				break
			}
			child = (child + cl + 3) &^ 3
		}
		if !found {
			return 0, 0, false
		}
	}
}
