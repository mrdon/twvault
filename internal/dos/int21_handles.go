package dos

import (
	"errors"
	"io"
	"os"
	"time"

	"github.com/mrdon/twvault/internal/cpu"
	"github.com/mrdon/twvault/internal/log"
)

// handle returns the open file for the handle in BX, setting error 6 if
// it isn't open.
func (m *Machine) handle() *openFile {
	o := m.files.get(m.CPU.R[cpu.BX])
	if o == nil {
		m.dosError(6)
	}
	return o
}

// read implements AH=3Fh.
func (m *Machine) read() {
	c := m.CPU
	o := m.handle()
	if o == nil {
		return
	}
	n := int(c.R[cpu.CX])
	var data []byte
	switch {
	case o.dev == "CON":
		var ready bool
		if data, ready = m.consoleRead(n); !ready {
			m.retry()
			return
		}
	case o.dev != "":
		// NUL and unsupported devices read as empty.
	case !o.canRead():
		m.dosError(5)
		return
	default:
		var pos int64
		if m.Events != nil {
			pos, _ = o.f.Seek(0, io.SeekCurrent)
			defer func() { m.Events.File("read", o.name, pos, data) }()
		}
		buf := make([]byte, n)
		got, err := io.ReadFull(o.f, buf)
		if lockViolation(err) && got == 0 {
			log.Debug("read of a locked range", "file", o.name)
			m.dosError(0x21)
			return
		}
		if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) && !lockViolation(err) {
			log.Warn("read failed", "file", o.name, "err", err)
			m.dosError(5)
			return
		}
		data = buf[:got]
	}
	if len(data) > n {
		data = data[:n]
	}
	m.writeBytes(c.S[cpu.DS], c.R[cpu.DX], data)
	c.R[cpu.AX] = uint16(len(data))
	m.dosOK()
}

// write implements AH=40h. A zero-length write truncates or extends the
// file to the current position.
func (m *Machine) write() {
	c := m.CPU
	o := m.handle()
	if o == nil {
		return
	}
	n := c.R[cpu.CX]
	switch {
	case o.dev == "CON":
		m.consoleWrite(m.readBytes(c.S[cpu.DS], c.R[cpu.DX], int(n)))
	case o.dev != "":
	case !o.canWrite():
		m.dosError(5)
		return
	case n == 0:
		pos, err := o.f.Seek(0, io.SeekCurrent)
		if err == nil {
			err = o.f.Truncate(pos)
		}
		if err != nil {
			m.dosError(5)
			return
		}
		o.written = true
	default:
		data := m.readBytes(c.S[cpu.DS], c.R[cpu.DX], int(n))
		if m.Events != nil {
			pos, _ := o.f.Seek(0, io.SeekCurrent)
			m.Events.File("write", o.name, pos, data)
		}
		got, err := o.f.Write(data)
		o.written = true
		if err != nil {
			if lockViolation(err) {
				log.Debug("write to a locked range", "file", o.name)
				if got == 0 {
					m.dosError(0x21)
					return
				}
			} else {
				log.Warn("write failed", "file", o.name, "err", err)
				if got == 0 {
					m.dosError(5)
					return
				}
			}
		}
		n = uint16(got)
	}
	c.R[cpu.AX] = n
	m.dosOK()
}

// seek implements AH=42h.
func (m *Machine) seek() {
	c := m.CPU
	o := m.handle()
	if o == nil {
		return
	}
	whence := c.AL()
	if whence > 2 {
		m.dosError(1)
		return
	}
	raw := uint32(c.R[cpu.CX])<<16 | uint32(c.R[cpu.DX])
	var pos int64
	if o.f != nil {
		off := int64(int32(raw))
		if whence == io.SeekStart {
			off = int64(raw)
		}
		var err error
		if pos, err = o.f.Seek(off, int(whence)); err != nil {
			m.dosError(0x19)
			return
		}
	}
	c.R[cpu.AX] = uint16(pos)
	c.R[cpu.DX] = uint16(pos >> 16)
	m.dosOK()
}

// ioctl implements AH=44h.
func (m *Machine) ioctl() {
	c := m.CPU
	al := c.AL()
	if al == 0x08 || al == 0x09 { // block-device queries take a drive in BL
		if al == 0x08 {
			c.R[cpu.AX] = 1 // fixed
		} else {
			c.R[cpu.DX] = 0 // local
		}
		m.dosOK()
		return
	}
	if al == 0x0B {
		// Set sharing retry count/delay: accepted (there is no retry to do;
		// lock conflicts fail at once). DOS fails this when SHARE is not
		// loaded, which TW2002 v3 uses as its SHARE check.
		m.dosOK()
		return
	}
	o := m.handle()
	if o == nil {
		return
	}
	switch al {
	case 0x00:
		info := devInfo(o)
		c.R[cpu.DX], c.R[cpu.AX] = info, info
	case 0x01:
	case 0x06:
		c.SetAL(m.inputStatus(o))
	case 0x07:
		c.SetAL(0xFF)
	case 0x0A:
		c.R[cpu.DX] = 0
	default:
		m.dosError(1)
		return
	}
	m.dosOK()
}

// devInfo is the IOCTL device information word for an open file.
func devInfo(o *openFile) uint16 {
	switch o.dev {
	case "":
		info := uint16(2) // drive C:
		if !o.written {
			info |= 0x40
		}
		return info
	case "CON":
		return 0x80D3
	case "NUL":
		return 0x8084
	}
	return 0x80C0
}

func (m *Machine) inputStatus(o *openFile) byte {
	switch o.dev {
	case "CON":
		if in := m.local.In; in != nil {
			if _, ok := in.peek(); ok {
				return 0xFF
			}
			m.idle.poll(m.Console.In)
		}
		return 0
	case "":
		pos, err1 := o.f.Seek(0, io.SeekCurrent)
		st, err2 := o.f.Stat()
		if err1 == nil && err2 == nil && pos < st.Size() {
			return 0xFF
		}
		return 0
	}
	return 0
}

// lock implements AH=5Ch: lock (AL=0) or unlock (AL=1) a byte range.
func (m *Machine) lock() {
	c := m.CPU
	o := m.handle()
	if o == nil {
		return
	}
	al := c.AL()
	if al > 1 {
		m.dosError(1)
		return
	}
	off := int64(uint32(c.R[cpu.CX])<<16 | uint32(c.R[cpu.DX]))
	n := int64(uint32(c.R[cpu.SI])<<16 | uint32(c.R[cpu.DI]))
	if m.Events != nil && o.f != nil {
		typ := "lock"
		if al == 1 {
			typ = "unlock"
		}
		m.Events.Locked(typ, o.name, off, n)
	}
	if o.f == nil || n == 0 || !m.Share {
		m.dosOK()
		return
	}
	if al == 1 {
		for i, l := range o.locks {
			if l.off == off && l.n == n {
				if err := locker.Unlock(o.f, off, n); err != nil {
					log.Warn("unlock failed", "file", o.name, "err", err)
				}
				o.locks = append(o.locks[:i], o.locks[i+1:]...)
				m.dosOK()
				return
			}
		}
		m.dosError(0x21)
		return
	}
	for _, l := range o.locks {
		if off < l.off+l.n && l.off < off+n {
			m.dosError(0x21)
			return
		}
	}
	if err := locker.Lock(o.f, off, n, true); err != nil {
		log.Debug("lock conflict", "file", o.name, "off", off, "n", n, "err", err)
		m.dosError(0x21)
		return
	}
	o.locks = append(o.locks, lockRange{off, n})
	m.dosOK()
}

// fileTime implements AH=57h: get (AL=0) or set (AL=1) the file's date
// and time in DOS packed format.
func (m *Machine) fileTime() {
	c := m.CPU
	o := m.handle()
	if o == nil {
		return
	}
	switch c.AL() {
	case 0:
		t := m.clock
		if o.f != nil {
			if st, err := o.f.Stat(); err == nil {
				t = st.ModTime()
			}
		}
		c.R[cpu.CX], c.R[cpu.DX] = m.fileDateTime(t)
	case 1:
		if o.f != nil {
			t := fromDosDateTime(c.R[cpu.CX], c.R[cpu.DX])
			if err := os.Chtimes(o.f.Name(), t, t); err != nil {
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

// commit implements AH=68h/6Ah.
func (m *Machine) commit() {
	o := m.handle()
	if o == nil {
		return
	}
	if o.f != nil {
		if err := o.f.Sync(); err != nil {
			log.Warn("sync failed", "file", o.name, "err", err)
		}
	}
	m.dosOK()
}

// dosDateTime packs t into DOS time and date words.
func dosDateTime(t time.Time) (tm, date uint16) {
	t = t.Local()
	y := t.Year()
	if y < 1980 {
		return 0, 1<<5 | 1
	}
	if y > 2107 {
		y = 2107
	}
	tm = uint16(t.Hour()<<11 | t.Minute()<<5 | t.Second()/2)
	date = uint16((y-1980)<<9 | int(t.Month())<<5 | t.Day())
	return tm, date
}

func fromDosDateTime(tm, date uint16) time.Time {
	return time.Date(int(date>>9)+1980, time.Month(date>>5&0x0F), int(date&0x1F),
		int(tm>>11), int(tm>>5&0x3F), int(tm&0x1F)*2, 0, time.Local)
}
