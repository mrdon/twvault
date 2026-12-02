package dos

import (
	"errors"
	"io/fs"
	"os"
	"strings"

	"github.com/mrdon/twvault/internal/cpu"
	"github.com/mrdon/twvault/internal/log"
)

// int21File handles the drive, directory, file and handle services.
func (m *Machine) int21File(ah byte) bool {
	c := m.CPU
	switch ah {
	case 0x0E: // select drive: only C: exists; AL = number of drives
		c.SetAL(3)
	case 0x19: // current drive
		c.SetAL(2)
	case 0x1A:
		m.dta = [2]uint16{c.S[cpu.DS], c.R[cpu.DX]}
	case 0x2F:
		c.S[cpu.ES], c.R[cpu.BX] = m.dta[0], m.dta[1]
	case 0x36:
		m.diskFree()
	case 0x39, 0x3A, 0x3B, 0x41:
		m.pathOp(ah, m.asciiz(c.S[cpu.DS], c.R[cpu.DX]))
	case 0x3C:
		h, _, code := m.doOpen(m.asciiz(c.S[cpu.DS], c.R[cpu.DX]), accRW, actReplace, actOpen, c.R[cpu.CX])
		m.openResult(h, 0, code, false)
	case 0x3D:
		h, _, code := m.doOpen(m.asciiz(c.S[cpu.DS], c.R[cpu.DX]), c.AL(), actOpen, actFail, 0)
		m.openResult(h, 0, code, false)
	case 0x3E:
		if o := m.files.get(c.R[cpu.BX]); o != nil && o.f != nil {
			m.Events.Opened("close", o.name, int(c.R[cpu.BX]))
		}
		if !m.files.close(c.R[cpu.BX]) {
			m.dosError(6)
			return true
		}
		m.dosOK()
	case 0x3F:
		m.read()
	case 0x40:
		m.write()
	case 0x42:
		m.seek()
	case 0x43:
		m.attributes()
	case 0x44:
		m.ioctl()
	case 0x45:
		h, code := m.files.dup(c.R[cpu.BX])
		m.openResult(h, 0, code, false)
	case 0x46:
		if code := m.files.dup2(c.R[cpu.BX], c.R[cpu.CX]); code != 0 {
			m.dosError(code)
			return true
		}
		m.dosOK()
	case 0x47:
		m.getCwd()
	case 0x4E:
		m.findFirst()
	case 0x4F:
		m.findNext()
	case 0x56:
		m.rename()
	case 0x57:
		m.fileTime()
	case 0x5A:
		m.createTemp()
	case 0x5B:
		h, _, code := m.doOpen(m.asciiz(c.S[cpu.DS], c.R[cpu.DX]), accRW, actFail, actOpen, c.R[cpu.CX])
		m.openResult(h, 0, code, false)
	case 0x5C:
		m.lock()
	case 0x67:
		m.dosOK()
	case 0x68, 0x6A:
		m.commit()
	case 0x6C:
		m.extOpen()
	default:
		return false
	}
	return true
}

// diskFree implements AH=36h, reporting a 64MB drive with 32MB free.
func (m *Machine) diskFree() {
	c := m.CPU
	if dl := byte(c.R[cpu.DX]); dl != 0 && dl != 3 {
		c.R[cpu.AX] = 0xFFFF
		return
	}
	c.R[cpu.AX] = 8     // sectors per cluster
	c.R[cpu.BX] = 8192  // free clusters
	c.R[cpu.CX] = 512   // bytes per sector
	c.R[cpu.DX] = 16384 // total clusters
}

// pathOp implements mkdir, rmdir, chdir and delete.
func (m *Machine) pathOp(ah byte, name string) {
	log.Debug("path op", "ah", ah, "name", name)
	host := m.FS.Resolve(name)
	st, err := os.Stat(host)
	switch ah {
	case 0x39:
		if err == nil {
			m.dosError(5)
			return
		}
		if code := missingErr(host); code != 2 {
			m.dosError(code)
			return
		}
		err = os.Mkdir(host, 0o755)
	case 0x3A:
		if err != nil || !st.IsDir() {
			m.dosError(3)
			return
		}
		if strings.EqualFold(host, m.FS.Resolve(`\`+m.FS.Cwd())) {
			m.dosError(0x10)
			return
		}
		err = os.Remove(host)
	case 0x3B:
		if !m.FS.Chdir(name) {
			m.dosError(3)
			return
		}
	case 0x41:
		if err != nil {
			m.dosError(missingErr(host))
			return
		}
		if st.IsDir() || st.Mode().Perm()&0o200 == 0 {
			m.dosError(5)
			return
		}
		err = os.Remove(host)
	}
	if err != nil {
		m.dosError(hostErr(err))
		return
	}
	m.dosOK()
}

// attributes implements AH=43h: get (AL=0) or set (AL=1) file attributes.
func (m *Machine) attributes() {
	c := m.CPU
	host := m.FS.Resolve(m.asciiz(c.S[cpu.DS], c.R[cpu.DX]))
	st, err := os.Stat(host)
	if err != nil {
		m.dosError(missingErr(host))
		return
	}
	switch c.AL() {
	case 0:
		c.R[cpu.CX] = uint16(dosAttr(st))
		c.R[cpu.AX] = c.R[cpu.CX]
	case 1:
		if !st.IsDir() {
			if err := os.Chmod(host, hostPerm(c.R[cpu.CX])); err != nil {
				m.dosError(5)
				return
			}
		}
	default:
		m.dosError(1)
		return
	}
	m.dosOK()
}

// dosAttr maps host file info to DOS attribute bits.
func dosAttr(st fs.FileInfo) byte {
	if st.IsDir() {
		return 0x10
	}
	a := byte(0x20)
	if st.Mode().Perm()&0o200 == 0 {
		a |= 0x01
	}
	return a
}

// getCwd implements AH=47h.
func (m *Machine) getCwd() {
	c := m.CPU
	if dl := byte(c.R[cpu.DX]); dl != 0 && dl != 3 {
		m.dosError(0x0F)
		return
	}
	m.writeBytes(c.S[cpu.DS], c.R[cpu.SI], append([]byte(strings.ToUpper(m.FS.Cwd())), 0))
	c.R[cpu.AX] = 0x0100
	m.dosOK()
}

// rename implements AH=56h: rename DS:DX to ES:DI.
func (m *Machine) rename() {
	c := m.CPU
	oldHost := m.FS.Resolve(m.asciiz(c.S[cpu.DS], c.R[cpu.DX]))
	newHost := m.FS.Resolve(m.asciiz(c.S[cpu.ES], c.R[cpu.DI]))
	if _, err := os.Stat(oldHost); err != nil {
		m.dosError(missingErr(oldHost))
		return
	}
	if _, err := os.Lstat(newHost); err == nil {
		m.dosError(5)
		return
	} else if !errors.Is(err, fs.ErrNotExist) {
		m.dosError(5)
		return
	}
	if code := missingErr(newHost); code != 2 {
		m.dosError(code)
		return
	}
	if err := os.Rename(oldHost, newHost); err != nil {
		m.dosError(hostErr(err))
		return
	}
	m.dosOK()
}
