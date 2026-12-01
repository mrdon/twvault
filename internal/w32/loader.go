package w32

import (
	"debug/pe"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Module is a PE image mapped into guest memory.
type Module struct {
	Name    string // lower-case file name
	Path    string
	Base    uint32
	Size    uint32
	Entry   uint32
	Exports map[string]uint32
}

const (
	thunkBase = 0xFE000000
	thunkSize = 0x00100000
	// HostReturn is a return address that ends a host-initiated guest call.
	HostReturn = thunkBase
)

func (m *Machine) LoadPE(path string) (*Module, error) {
	f, err := pe.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	oh, ok := f.OptionalHeader.(*pe.OptionalHeader32)
	if !ok {
		return nil, fmt.Errorf("%s: not a PE32 image", path)
	}
	mod := &Module{
		Name:    strings.ToLower(filepath.Base(path)),
		Path:    path,
		Base:    oh.ImageBase,
		Size:    oh.SizeOfImage,
		Entry:   oh.ImageBase + oh.AddressOfEntryPoint,
		Exports: map[string]uint32{},
	}
	c := m.CPU
	if c.Mapped(mod.Base) {
		return nil, fmt.Errorf("%s: preferred base %#x taken (relocation not implemented)", path, mod.Base)
	}
	c.Map(mod.Base, mod.Size)
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	c.WriteBytes(mod.Base, raw[:oh.SizeOfHeaders])
	for _, s := range f.Sections {
		data, err := io.ReadAll(s.Open())
		if err != nil {
			return nil, err
		}
		if uint32(len(data)) > s.VirtualSize && s.VirtualSize != 0 {
			data = data[:s.VirtualSize]
		}
		c.WriteBytes(mod.Base+s.VirtualAddress, data)
	}
	// Exports.
	if ed := oh.DataDirectory[0]; ed.Size != 0 {
		d := mod.Base + ed.VirtualAddress
		ordBase := c.R32(d + 16)
		nFuncs, nNames := c.R32(d+20), c.R32(d+24)
		funcs, names, ords := mod.Base+c.R32(d+28), mod.Base+c.R32(d+32), mod.Base+c.R32(d+36)
		for i := uint32(0); i < nNames; i++ {
			name := c.CString(mod.Base + c.R32(names+4*i))
			ord := uint32(c.R16(ords + 2*i))
			mod.Exports[name] = mod.Base + c.R32(funcs+4*ord)
		}
		for i := uint32(0); i < nFuncs; i++ {
			mod.Exports[fmt.Sprintf("#%d", ordBase+i)] = mod.Base + c.R32(funcs+4*i)
		}
	}
	m.Modules[mod.Name] = mod
	m.byBase = append(m.byBase, mod)
	// Imports.
	if id := oh.DataDirectory[1]; id.Size != 0 {
		for d := mod.Base + id.VirtualAddress; c.R32(d+12) != 0; d += 20 {
			dll := strings.ToLower(c.CString(mod.Base + c.R32(d+12)))
			lookup, iat := c.R32(d), c.R32(d+16)
			if lookup == 0 {
				lookup = iat
			}
			if err := m.ensureDLL(dll, filepath.Dir(path)); err != nil {
				return nil, err
			}
			for i := uint32(0); ; i++ {
				e := c.R32(mod.Base + lookup + 4*i)
				if e == 0 {
					break
				}
				var fn string
				if e&0x80000000 != 0 {
					fn = fmt.Sprintf("#%d", e&0xFFFF)
				} else {
					fn = c.CString(mod.Base + e + 2)
				}
				c.W32(mod.Base+iat+4*i, m.Resolve(dll, fn))
			}
		}
	}
	return mod, nil
}

// ensureDLL loads a real DLL from the program directory when it is one of
// the game's own (Vcl40.bpl); system DLLs stay emulated.
func (m *Machine) ensureDLL(dll, dir string) error {
	if _, ok := m.Modules[dll]; ok || m.Emulated(dll) {
		return nil
	}
	for _, d := range []string{dir, filepath.Dir(dir)} {
		ents, _ := os.ReadDir(d)
		for _, e := range ents {
			if strings.ToLower(e.Name()) == dll {
				mod, err := m.LoadPE(filepath.Join(d, e.Name()))
				if err != nil {
					return err
				}
				m.initOrder = append(m.initOrder, mod)
				return nil
			}
		}
	}
	m.emulated[dll] = true // unknown DLL: every call becomes a stub
	return nil
}

// Resolve returns the guest address for dll!fn: a real export if the DLL is
// loaded, otherwise an emulation thunk.
func (m *Machine) Resolve(dll, fn string) uint32 {
	dll = strings.ToLower(dll)
	if !strings.Contains(dll, ".") {
		dll += ".dll"
	}
	if mod, ok := m.Modules[dll]; ok {
		if a, ok := mod.Exports[fn]; ok {
			return a
		}
		return m.thunk(dll, fn) // missing export: will stop when called
	}
	return m.thunk(dll, fn)
}

func (m *Machine) thunk(dll, fn string) uint32 {
	key := dll + "!" + fn
	if a, ok := m.thunkAddr[key]; ok {
		return a
	}
	a := thunkBase + uint32(len(m.thunks))*4
	m.thunks = append(m.thunks, key)
	m.thunkAddr[key] = a
	return a
}

// ModuleAt names the module containing a, for log lines.
func (m *Machine) ModuleAt(a uint32) string {
	for _, mod := range m.byBase {
		if a >= mod.Base && a < mod.Base+mod.Size {
			return mod.Name
		}
	}
	return "?"
}
