package dos

import (
	"os"

	"github.com/mrdon/twvault/internal/log"
)

// Maximum number of DOS handles per Machine.
const maxHandles = 255

// DOS access modes (low bits of the open mode).
const (
	accRead  = 0
	accWrite = 1
	accRW    = 2
)

// openFile is one DOS system file table entry: an open file or device
// shared by every handle dup'd from it, with a common file pointer.
type openFile struct {
	refs    int
	dev     string   // device name ("CON", "NUL", ...) or "" for a file
	f       *os.File // host file (nil for devices)
	name    string   // DOS path as opened, for logging
	access  byte     // accRead, accWrite or accRW
	written bool
	locks   []lockRange // DOS record locks (INT 21h AH=5Ch) held
}

type lockRange struct{ off, n int64 }

func (o *openFile) canRead() bool  { return o.access != accWrite }
func (o *openFile) canWrite() bool { return o.access != accRead }

func (o *openFile) release() {
	o.refs--
	if o.refs > 0 || o.f == nil {
		return
	}
	locker.Release(o.f)
	if err := o.f.Close(); err != nil {
		log.Warn("close failed", "file", o.name, "err", err)
	}
	o.f = nil
}

// handleTable maps DOS handles to open files. Handles 0-4 are the
// predefined stdin, stdout, stderr (CON), AUX and PRN.
type handleTable struct {
	h [maxHandles]*openFile
}

func newHandleTable() *handleTable {
	t := &handleTable{}
	con := &openFile{dev: "CON", name: "CON", access: accRW, refs: 3}
	t.h[0], t.h[1], t.h[2] = con, con, con
	t.h[3] = &openFile{dev: "AUX", name: "AUX", access: accRW, refs: 1}
	t.h[4] = &openFile{dev: "PRN", name: "PRN", access: accRW, refs: 1}
	return t
}

// get returns the open file for handle n, or nil.
func (t *handleTable) get(n uint16) *openFile {
	if int(n) >= maxHandles {
		return nil
	}
	return t.h[n]
}

// add assigns o to the lowest free handle; ok is false if the table is full.
func (t *handleTable) add(o *openFile) (uint16, bool) {
	for i, e := range t.h {
		if e == nil {
			t.h[i] = o
			return uint16(i), true
		}
	}
	return 0, false
}

// close releases handle n; it reports false if n wasn't open.
func (t *handleTable) close(n uint16) bool {
	o := t.get(n)
	if o == nil {
		return false
	}
	t.h[n] = nil
	o.release()
	return true
}

// dup makes a new handle sharing n's open file.
func (t *handleTable) dup(n uint16) (uint16, uint16) {
	o := t.get(n)
	if o == nil {
		return 0, 6
	}
	h, ok := t.add(o)
	if !ok {
		return 0, 4
	}
	o.refs++
	return h, 0
}

// dup2 makes handle dst refer to src's open file, closing dst first.
func (t *handleTable) dup2(src, dst uint16) uint16 {
	o := t.get(src)
	if o == nil || int(dst) >= maxHandles {
		return 6
	}
	if src == dst {
		return 0
	}
	t.close(dst)
	t.h[dst] = o
	o.refs++
	return 0
}

// closeAll closes every handle, as DOS does at process exit.
func (t *handleTable) closeAll() {
	for i := range t.h {
		t.close(uint16(i))
	}
}
