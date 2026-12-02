package dos

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/mrdon/twvault/internal/cpu"
	"github.com/mrdon/twvault/internal/log"
)

// What to do when opening a path that exists / doesn't exist, as in the
// action word of INT 21h AH=6Ch.
const (
	actFail    = 0
	actOpen    = 1 // exists: open it; missing: create it
	actReplace = 2 // exists: truncate it
)

// Results reported in CX by AH=6Ch.
const (
	resOpened   = 1
	resCreated  = 2
	resReplaced = 3
)

// openExisting opens an existing host file for a DOS open.
// Files are opened read-write when possible, whatever the DOS access mode,
// so exclusive record locks work; DOS access is enforced separately.
func openExisting(host string, access byte) (*os.File, uint16) {
	f, err := os.OpenFile(host, os.O_RDWR, 0)
	if err == nil {
		return f, 0
	}
	if access != accRead || !errors.Is(err, fs.ErrPermission) {
		return nil, hostErr(err)
	}
	f, err = os.Open(host)
	if err != nil {
		return nil, hostErr(err)
	}
	return f, 0
}

// hostErr maps a host error to a DOS error code.
func hostErr(err error) uint16 {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return 2
	case errors.Is(err, fs.ErrExist):
		return 0x50
	}
	return 5
}

// missingErr returns 2 (file not found) or 3 (path not found) for a host
// path that doesn't exist.
func missingErr(host string) uint16 {
	if st, err := os.Stat(filepath.Dir(host)); err == nil && st.IsDir() {
		return 2
	}
	return 3
}

// hostPerm is the host permission for DOS attributes (read-only → 0444).
func hostPerm(attr uint16) os.FileMode {
	if attr&0x01 != 0 {
		return 0o444
	}
	return 0o644
}

// doOpen opens or creates a DOS path. mode is the DOS open mode byte;
// ifExists is actFail/actOpen/actReplace and ifMissing actFail/actOpen.
// It returns the handle, the action taken (resOpened...) and a DOS error.
func (m *Machine) doOpen(name string, mode byte, ifExists, ifMissing int, attr uint16) (uint16, uint16, uint16) {
	access, share := mode&7, (mode>>4)&7
	if access > accRW || share > shareDenyNone {
		return 0, 0, 0x0C
	}
	if dev := deviceName(name); dev != "" {
		h, ok := m.files.add(&openFile{dev: dev, name: dev, access: access, refs: 1})
		if !ok {
			return 0, 0, 4
		}
		return h, resOpened, 0
	}
	host := m.FS.Resolve(name)
	st, err := os.Stat(host)
	var f *os.File
	res := uint16(resOpened)
	switch {
	case err == nil:
		if st.IsDir() {
			return 0, 0, 5
		}
		if ifExists == actFail {
			return 0, 0, 0x50
		}
		if st.Mode().Perm()&0o200 == 0 && (access != accRead || ifExists == actReplace) {
			return 0, 0, 5
		}
		var code uint16
		if f, code = openExisting(host, access); code != 0 {
			return 0, 0, code
		}
		if ifExists == actReplace {
			res = resReplaced
		}
	case errors.Is(err, fs.ErrNotExist):
		if ifMissing == actFail {
			return 0, 0, missingErr(host)
		}
		if code := missingErr(host); code != 2 {
			return 0, 0, code
		}
		if f, err = os.OpenFile(host, os.O_RDWR|os.O_CREATE|os.O_EXCL, hostPerm(attr)); err != nil {
			return 0, 0, hostErr(err)
		}
		res = resCreated
	default:
		return 0, 0, hostErr(err)
	}
	if m.Share {
		if code := acquireShare(f, access, share); code != 0 {
			locker.Close(f)
			return 0, 0, code
		}
	}
	if res == resReplaced {
		if err := f.Truncate(0); err != nil {
			locker.Close(f)
			return 0, 0, hostErr(err)
		}
	}
	o := &openFile{f: f, name: name, access: access, refs: 1, written: res != resOpened}
	h, ok := m.files.add(o)
	if !ok {
		o.release()
		return 0, 0, 4
	}
	m.Events.Opened("open", name, int(h))
	log.Debug("open", "name", name, "host", host, "mode", fmt.Sprintf("%02X", mode), "handle", h, "res", res)
	return h, res, 0
}

// openResult reports a doOpen result in AX (and CX for AH=6Ch).
func (m *Machine) openResult(h, res, code uint16, setCX bool) {
	if code != 0 {
		m.dosError(code)
		return
	}
	m.CPU.R[cpu.AX] = h
	if setCX {
		m.CPU.R[cpu.CX] = res
	}
	m.dosOK()
}

// extOpen implements AH=6Ch extended open/create.
func (m *Machine) extOpen() {
	c := m.CPU
	if c.AL() != 0 {
		m.dosError(1)
		return
	}
	name := m.asciiz(c.S[cpu.DS], c.R[cpu.SI])
	act := c.R[cpu.DX]
	ifExists, ifMissing := int(act&0x0F), int(act>>4&0x0F)
	if ifExists > actReplace || ifMissing > actOpen {
		m.dosError(1)
		return
	}
	h, res, code := m.doOpen(name, byte(c.R[cpu.BX]), ifExists, ifMissing, c.R[cpu.CX])
	m.openResult(h, res, code, true)
}

// createTemp implements AH=5Ah: create a uniquely named file in the
// directory DS:DX, appending its name to the path in guest memory.
func (m *Machine) createTemp() {
	c := m.CPU
	seg, off := c.S[cpu.DS], c.R[cpu.DX]
	dir := m.asciiz(seg, off)
	sep := ""
	if dir != "" && dir[len(dir)-1] != '\\' && dir[len(dir)-1] != ':' && dir[len(dir)-1] != '/' {
		sep = `\`
	}
	seed := uint32(time.Now().UnixNano())
	for i := uint32(0); i < 1000; i++ {
		name := fmt.Sprintf("%08X", seed+i*7919)
		h, _, code := m.doOpen(dir+sep+name, accRW, actFail, actOpen, c.R[cpu.CX])
		if code == 0x50 {
			continue
		}
		if code == 0 {
			m.writeBytes(seg, off+uint16(len(dir)), append([]byte(sep+name), 0))
		}
		m.openResult(h, 0, code, false)
		return
	}
	m.dosError(5)
}
