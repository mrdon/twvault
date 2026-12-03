package dos

import (
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/mrdon/twvault/internal/cpu"
	"github.com/mrdon/twvault/internal/log"
)

// There is no COMMAND.COM on the emulated drive. Programs that shell out
// to it (e.g. Turbo BASIC's SHELL "type file.ans") get a tiny built-in
// command interpreter instead, which runs a few internal commands in
// process. Anything else still fails as "file not found".

// execShell handles INT 21h AH=4Bh AL=00 when the program being run is
// COMMAND.COM with a "/C command" tail. It reports whether it handled the
// call (and set the result).
func (m *Machine) execShell() bool {
	c := m.CPU
	if c.AL() != 0 {
		return false
	}
	path := strings.ToUpper(m.asciiz(c.S[cpu.DS], c.R[cpu.DX]))
	if !strings.HasSuffix(path, "COMMAND.COM") {
		return false
	}
	// Parameter block at ES:BX: +2 is a far pointer to the command tail
	// (length byte, text, CR).
	es, bx := c.S[cpu.ES], c.R[cpu.BX]
	toff, tseg := c.Read16(es, bx+2), c.Read16(es, bx+4)
	n := int(c.Read8(tseg, toff))
	tail := strings.TrimSpace(strings.TrimRight(string(m.readBytes(tseg, toff+1, n)), "\r"))
	cmd, ok := cutSwitchC(tail)
	if !ok {
		return false
	}
	verb, arg, _ := strings.Cut(strings.TrimSpace(cmd), " ")
	arg = strings.TrimSpace(arg)
	switch strings.ToUpper(verb) {
	case "TYPE":
		m.shellType(arg)
	case "CLS":
		m.consoleWrite([]byte("\x1b[2J"))
	case "ERASE", "DEL":
		// BIGBANG runs "erase avoids.dat"; without it a new universe keeps
		// the previous one's avoided sectors.
		m.shellErase(arg)
	default:
		log.Warn("shell command not supported", "cmd", cmd)
		return false
	}
	log.Debug("shell", "cmd", cmd)
	m.dosOK()
	return true
}

// cutSwitchC returns the command after a leading /C (case-insensitive).
func cutSwitchC(tail string) (string, bool) {
	if len(tail) < 2 || tail[0] != '/' || (tail[1] != 'C' && tail[1] != 'c') {
		return "", false
	}
	return tail[2:], true
}

// shellType is TYPE: copy a file to the console, stopping at ^Z.
func (m *Machine) shellType(name string) {
	data, err := os.ReadFile(m.FS.Resolve(name))
	if err != nil {
		m.consoleWrite([]byte("File not found - " + strings.ToUpper(name) + "\r\n"))
		return
	}
	if i := strings.IndexByte(string(data), 0x1A); i >= 0 {
		data = data[:i]
	}
	m.consoleWrite(data)
}

// shellErase is ERASE/DEL: delete the named file, or every file in its
// directory matching a DOS wildcard (* and ?). Like DOS, a name that
// matches nothing prints "File not found".
func (m *Machine) shellErase(name string) {
	host := m.FS.Resolve(name)
	pattern := strings.ToUpper(filepath.Base(host))
	if !strings.ContainsAny(pattern, "*?") {
		if fi, err := os.Stat(host); err == nil && fi.Mode().IsRegular() && os.Remove(host) == nil {
			return
		}
		m.consoleWrite([]byte("File not found\r\n"))
		return
	}
	dir := filepath.Dir(host)
	entries, err := os.ReadDir(dir)
	found := false
	if err == nil {
		for _, e := range entries {
			if !e.Type().IsRegular() {
				continue
			}
			if ok, _ := path.Match(pattern, strings.ToUpper(e.Name())); ok {
				found = os.Remove(filepath.Join(dir, e.Name())) == nil || found
			}
		}
	}
	if !found {
		m.consoleWrite([]byte("File not found\r\n"))
	}
}
