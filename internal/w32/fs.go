package w32

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Files. Guest paths under C:\TWGS\GAME (WinGameDir, where TWGS installs
// the game) map to Machine.Root on the host, matched case-insensitively.
// Byte-range locks always succeed (one process).

// WinGameDir is the guest path of the game directory.
const WinGameDir = `C:\TWGS\GAME`

const winRoot = WinGameDir

type fileObj struct {
	f     *os.File
	path  string
	share uint32 // FILE_SHARE_* the opener allowed
}

const fileShareDelete = 4

// deleteBlocked reports whether an open handle forbids deleting path, as
// Windows does (Linux would unlink a file that is still open).
func (m *Machine) deleteBlocked(path string) bool {
	for _, o := range m.handles {
		if o.file != nil && o.file.path == path && o.file.share&fileShareDelete == 0 {
			return true
		}
	}
	return false
}

type findObj struct {
	entries []fs.DirEntry
	dir     string
	pat     string
	i       int
}

func (m *Machine) winAbs(p string) string {
	p = strings.ReplaceAll(p, "/", `\`)
	if len(p) >= 2 && p[1] == ':' {
		return p
	}
	if strings.HasPrefix(p, `\`) {
		return "C:" + p
	}
	return strings.TrimSuffix(m.cwd, `\`) + `\` + p
}

// hostPath maps a guest path to the host; ok=false if outside C:\TWGS.
func (m *Machine) hostPath(p string) (string, bool) {
	abs := m.winAbs(p)
	up := strings.ToUpper(abs)
	root := strings.ToUpper(winRoot)
	// C:\TWGS\GAMEX is not inside C:\TWGS\GAME.
	if !strings.HasPrefix(up, root) || (len(up) > len(root) && up[len(root)] != '\\') {
		return "", false
	}
	// Resolve "." and ".." on the guest path first, so ".." can never
	// climb above the game directory into the host.
	var parts []string
	for _, part := range strings.Split(abs[len(winRoot):], `\`) {
		switch part {
		case "", ".":
		case "..":
			if len(parts) == 0 {
				return "", false
			}
			parts = parts[:len(parts)-1]
		default:
			// "/" is a host separator: filepath.Join would clean "a/../.."
			// into a climb out of the game directory.
			if strings.ContainsRune(part, '/') {
				return "", false
			}
			parts = append(parts, part)
		}
	}
	host := m.Root
	for _, part := range parts {
		host = filepath.Join(host, matchCase(host, part))
	}
	return host, true
}

func matchCase(dir, name string) string {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return name
	}
	for _, e := range ents {
		if strings.EqualFold(e.Name(), name) {
			return e.Name()
		}
	}
	return name
}

func winErr(err error) uint32 {
	switch {
	case err == nil:
		return 0
	case errors.Is(err, fs.ErrNotExist):
		return 2 // ERROR_FILE_NOT_FOUND
	case errors.Is(err, fs.ErrExist):
		return 80 // ERROR_FILE_EXISTS
	case errors.Is(err, fs.ErrPermission):
		return 5
	}
	return 31 // ERROR_GEN_FAILURE
}

func (m *Machine) fileOf(h uint32) *fileObj {
	if o := m.obj(h); o != nil {
		return o.file
	}
	return nil
}

func registerFiles(m *Machine) {
	k := "kernel32.dll"
	m.def(k, "CreateFileA", 7, func(m *Machine, a []uint32) uint32 {
		name := m.CPU.CString(a[0])
		host, ok := m.hostPath(name)
		if !ok {
			m.logf("CreateFile outside root: %s", name)
			m.lastErr = 3
			return 0xFFFFFFFF
		}
		flags := 0
		switch {
		case a[1]&0x40000000 != 0 && a[1]&0x80000000 != 0:
			flags = os.O_RDWR
		case a[1]&0x40000000 != 0:
			flags = os.O_WRONLY
		}
		existed := true
		if _, err := os.Stat(host); err != nil {
			existed = false
		}
		switch a[4] {
		case 1: // CREATE_NEW
			flags |= os.O_CREATE | os.O_EXCL
		case 2: // CREATE_ALWAYS
			flags |= os.O_CREATE | os.O_TRUNC
		case 4: // OPEN_ALWAYS
			flags |= os.O_CREATE
		case 5: // TRUNCATE_EXISTING
			flags |= os.O_TRUNC
		}
		f, err := os.OpenFile(host, flags, 0o644)
		if err != nil {
			m.lastErr = winErr(err)
			m.logf("CreateFile %s -> %v", name, err)
			return 0xFFFFFFFF
		}
		h := m.newHandle(&kobj{kind: "file", file: &fileObj{f: f, path: host, share: a[2]}})
		m.logf("open %s -> %x", name, h)
		m.lastErr = 0
		if existed && (a[4] == 2 || a[4] == 4) {
			m.lastErr = 183 // ERROR_ALREADY_EXISTS
		}
		return h
	})
	m.def(k, "ReadFile", 5, func(m *Machine, a []uint32) uint32 {
		fo := m.fileOf(a[0])
		if fo == nil {
			m.lastErr = 6
			return 0
		}
		buf := make([]byte, a[2])
		n, err := fo.f.Read(buf)
		if err != nil && err != io.EOF {
			m.lastErr = winErr(err)
			return 0
		}
		m.CPU.WriteBytes(a[1], buf[:n])
		if a[3] != 0 {
			m.CPU.W32(a[3], uint32(n))
		}
		return 1
	})
	m.def(k, "WriteFile", 5, func(m *Machine, a []uint32) uint32 {
		data := m.CPU.ReadBytes(a[1], int(a[2]))
		if a[0] >= 0x100 && a[0] <= 0x1FF { // std handles
			m.logf("stdout %q", data)
			if a[3] != 0 {
				m.CPU.W32(a[3], a[2])
			}
			return 1
		}
		fo := m.fileOf(a[0])
		if fo == nil {
			m.lastErr = 6
			return 0
		}
		n, err := fo.f.Write(data)
		if a[3] != 0 {
			m.CPU.W32(a[3], uint32(n))
		}
		if err != nil {
			m.lastErr = winErr(err)
			return 0
		}
		return 1
	})
	m.def(k, "SetFilePointer", 4, func(m *Machine, a []uint32) uint32 {
		fo := m.fileOf(a[0])
		if fo == nil {
			m.lastErr = 6
			return 0xFFFFFFFF
		}
		off := int64(int32(a[1]))
		if a[2] != 0 {
			off = int64(uint64(m.CPU.R32(a[2]))<<32 | uint64(a[1]))
		}
		pos, err := fo.f.Seek(off, int(a[3]))
		if err != nil {
			m.lastErr = winErr(err)
			return 0xFFFFFFFF
		}
		if a[2] != 0 {
			m.CPU.W32(a[2], uint32(pos>>32))
		}
		m.lastErr = 0
		return uint32(pos)
	})
	m.def(k, "GetFileSize", 2, func(m *Machine, a []uint32) uint32 {
		fo := m.fileOf(a[0])
		if fo == nil {
			return 0xFFFFFFFF
		}
		st, err := fo.f.Stat()
		if err != nil {
			return 0xFFFFFFFF
		}
		if a[1] != 0 {
			m.CPU.W32(a[1], uint32(st.Size()>>32))
		}
		return uint32(st.Size())
	})
	m.def(k, "SetEndOfFile", 1, func(m *Machine, a []uint32) uint32 {
		fo := m.fileOf(a[0])
		if fo == nil {
			return 0
		}
		pos, _ := fo.f.Seek(0, io.SeekCurrent)
		if err := fo.f.Truncate(pos); err != nil {
			return 0
		}
		return 1
	})
	m.def(k, "FlushFileBuffers", 1, ret(1))
	m.def(k, "CloseHandle", 1, func(m *Machine, a []uint32) uint32 {
		if fo := m.fileOf(a[0]); fo != nil {
			fo.f.Close()
			delete(m.handles, a[0])
		}
		return 1
	})
	m.def(k, "DeleteFileA", 1, func(m *Machine, a []uint32) uint32 {
		host, ok := m.hostPath(m.CPU.CString(a[0]))
		if !ok {
			return 0
		}
		if m.deleteBlocked(host) {
			m.lastErr = 32 // ERROR_SHARING_VIOLATION
			return 0
		}
		if err := os.Remove(host); err != nil {
			m.lastErr = winErr(err)
			return 0
		}
		return 1
	})
	m.def(k, "CreateDirectoryA", 2, func(m *Machine, a []uint32) uint32 {
		host, ok := m.hostPath(m.CPU.CString(a[0]))
		if !ok {
			m.lastErr = 3
			return 0
		}
		if err := os.Mkdir(host, 0o755); err != nil {
			m.lastErr = 183
			return 0
		}
		return 1
	})
	m.def(k, "GetFileAttributesA", 1, func(m *Machine, a []uint32) uint32 {
		host, ok := m.hostPath(m.CPU.CString(a[0]))
		if !ok {
			return 0xFFFFFFFF
		}
		st, err := os.Stat(host)
		if err != nil {
			m.lastErr = winErr(err)
			return 0xFFFFFFFF
		}
		if st.IsDir() {
			return 0x10
		}
		return 0x20
	})
	m.def(k, "CopyFileA", 3, func(m *Machine, a []uint32) uint32 {
		src, ok1 := m.hostPath(m.CPU.CString(a[0]))
		dst, ok2 := m.hostPath(m.CPU.CString(a[1]))
		if !ok1 || !ok2 {
			return 0
		}
		if a[2] != 0 {
			if _, err := os.Stat(dst); err == nil {
				m.lastErr = 80
				return 0
			}
		}
		b, err := os.ReadFile(src)
		if err == nil {
			err = os.WriteFile(dst, b, 0o644)
		}
		if err != nil {
			m.lastErr = winErr(err)
			return 0
		}
		return 1
	})
	m.def(k, "SetCurrentDirectoryA", 1, func(m *Machine, a []uint32) uint32 {
		m.cwd = strings.TrimSuffix(m.winAbs(m.CPU.CString(a[0])), `\`)
		return 1
	})
	m.def(k, "GetCurrentDirectoryA", 2, func(m *Machine, a []uint32) uint32 { return m.putStr(a[1], a[0], m.cwd) })
	for _, n := range []string{"LockFile", "UnlockFile"} {
		m.def(k, n, 5, ret(1))
	}
	m.def(k, "LockFileEx", 6, ret(1))
	m.def(k, "UnlockFileEx", 5, ret(1))
	m.def(k, "FindFirstFileA", 2, func(m *Machine, a []uint32) uint32 {
		pat := m.winAbs(m.CPU.CString(a[0]))
		i := strings.LastIndex(pat, `\`)
		hostDir, ok := m.hostPath(pat[:i])
		if !ok {
			m.lastErr = 3
			return 0xFFFFFFFF
		}
		ents, _ := os.ReadDir(hostDir)
		fo := &findObj{entries: ents, dir: hostDir, pat: strings.ToUpper(pat[i+1:])}
		h := m.newHandle(&kobj{kind: "find", find: fo})
		if !m.findNext(fo, a[1]) {
			m.lastErr = 2
			return 0xFFFFFFFF
		}
		return h
	})
	m.def(k, "FindNextFileA", 2, func(m *Machine, a []uint32) uint32 {
		o := m.obj(a[0])
		if o == nil || o.find == nil || !m.findNext(o.find, a[1]) {
			m.lastErr = 18 // ERROR_NO_MORE_FILES
			return 0
		}
		return 1
	})
	m.def(k, "FindClose", 1, ret(1))
	m.def(k, "FileTimeToLocalFileTime", 2, func(m *Machine, a []uint32) uint32 {
		m.CPU.W32(a[1], m.CPU.R32(a[0]))
		m.CPU.W32(a[1]+4, m.CPU.R32(a[0]+4))
		return 1
	})
	m.def(k, "FileTimeToDosDateTime", 3, func(m *Machine, a []uint32) uint32 {
		ft := uint64(m.CPU.R32(a[0])) | uint64(m.CPU.R32(a[0]+4))<<32
		t := time.Unix(int64(ft/10000000)-11644473600, 0)
		m.CPU.W16(a[1], uint16((t.Year()-1980)<<9|int(t.Month())<<5|t.Day()))
		m.CPU.W16(a[2], uint16(t.Hour()<<11|t.Minute()<<5|t.Second()/2))
		return 1
	})
	m.def(k, "GetDiskFreeSpaceA", 5, func(m *Machine, a []uint32) uint32 {
		for i, v := range []uint32{8, 512, 1000000, 2000000} {
			if a[i+1] != 0 {
				m.CPU.W32(a[i+1], v)
			}
		}
		return 1
	})
	// Directory change notifications: a handle that never fires.
	m.def(k, "FindFirstChangeNotificationA", 3, func(m *Machine, a []uint32) uint32 {
		return m.newHandle(&kobj{kind: "change"})
	})
	m.def(k, "FindNextChangeNotification", 1, ret(1))
	m.def(k, "FindCloseChangeNotification", 1, ret(1))
}

func (m *Machine) findNext(fo *findObj, out uint32) bool {
	for fo.i < len(fo.entries) {
		e := fo.entries[fo.i]
		fo.i++
		if ok, _ := filepath.Match(fo.pat, strings.ToUpper(e.Name())); !ok && fo.pat != "*.*" {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		c := m.CPU
		attr := uint32(0x20)
		if e.IsDir() {
			attr = 0x10
		}
		ft := uint64(info.ModTime().Unix()+11644473600) * 10000000
		c.W32(out, attr)
		for _, off := range []uint32{4, 12, 20} {
			c.W32(out+off, uint32(ft))
			c.W32(out+off+4, uint32(ft>>32))
		}
		c.W32(out+28, uint32(info.Size()>>32))
		c.W32(out+32, uint32(info.Size()))
		name := e.Name()
		if len(name) > 259 {
			name = name[:259]
		}
		c.WriteBytes(out+44, append([]byte(name), 0))
		c.WriteBytes(out+44+260, []byte{0})
		return true
	}
	return false
}
