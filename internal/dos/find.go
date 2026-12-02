package dos

import (
	"io/fs"
	"os"
	"sort"
	"strings"

	"github.com/mrdon/twvault/internal/cpu"
	"github.com/mrdon/twvault/internal/log"
)

// findState holds the remaining matches of a FindFirst/FindNext search.
type findState struct {
	matches []findEntry
}

type findEntry struct {
	name string // 8.3 upper-case name
	attr byte
	info fs.FileInfo // nil for "." and ".."
}

// findFirst implements AH=4Eh: CX attribute mask, DS:DX pattern.
func (m *Machine) findFirst() {
	c := m.CPU
	pattern := m.asciiz(c.S[cpu.DS], c.R[cpu.DX])
	mask := byte(c.R[cpu.CX])
	key := cpu.Linear(m.dta[0], m.dta[1])
	delete(m.find, key)
	if mask == 0x08 { // volume label only: none
		m.dosError(0x12)
		return
	}
	dir, file := splitDosPath(pattern)
	if file == "" {
		file = "*.*"
	}
	host := m.FS.Resolve(dir)
	entries, err := os.ReadDir(host)
	if err != nil {
		m.dosError(3)
		return
	}
	st := &findState{}
	if mask&0x10 != 0 && len(m.FS.normalize(dir)) > 0 {
		for _, n := range []string{".", ".."} {
			if matchPattern(file, n) {
				st.matches = append(st.matches, findEntry{name: n, attr: 0x10})
			}
		}
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	for _, e := range entries {
		name := dosName(e.Name())
		if name == "" || name == "." || name == ".." || !matchPattern(file, name) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		attr := dosAttr(info)
		if attr&0x10 != 0 && mask&0x10 == 0 {
			continue
		}
		st.matches = append(st.matches, findEntry{name: name, attr: attr, info: info})
	}
	log.Debug("findfirst", "pattern", pattern, "mask", mask, "matches", len(st.matches))
	if len(st.matches) == 0 {
		m.dosError(0x12)
		return
	}
	m.find[key] = st
	m.nextMatch(key, st)
}

// findNext implements AH=4Fh using the search state of the current DTA.
func (m *Machine) findNext() {
	key := cpu.Linear(m.dta[0], m.dta[1])
	st := m.find[key]
	if st == nil || len(st.matches) == 0 {
		delete(m.find, key)
		m.dosError(0x12)
		return
	}
	m.nextMatch(key, st)
}

// nextMatch writes the next match into the DTA.
func (m *Machine) nextMatch(key uint32, st *findState) {
	e := st.matches[0]
	st.matches = st.matches[1:]
	if len(st.matches) == 0 {
		delete(m.find, key)
	}
	seg, off := m.dta[0], m.dta[1]
	m.CPU.Write8(seg, off, 3) // drive (C: = 3)
	m.CPU.Write8(seg, off+0x15, e.attr)
	var tm, date uint16
	var size uint32
	if e.info != nil {
		tm, date = m.fileDateTime(e.info.ModTime())
		if !e.info.IsDir() {
			size = uint32(e.info.Size())
		}
	} else {
		date = 1<<5 | 1
	}
	m.CPU.Write16(seg, off+0x16, tm)
	m.CPU.Write16(seg, off+0x18, date)
	m.CPU.Write16(seg, off+0x1A, uint16(size))
	m.CPU.Write16(seg, off+0x1C, uint16(size>>16))
	name := make([]byte, 13)
	copy(name, e.name)
	m.writeBytes(seg, off+0x1E, name)
	m.CPU.R[cpu.AX] = 0
	m.dosOK()
}

// splitDosPath splits a DOS path into its directory and final component.
func splitDosPath(p string) (dir, file string) {
	i := strings.LastIndexAny(p, `\/:`)
	if i < 0 {
		return "", p
	}
	dir = p[:i+1]
	if strings.HasSuffix(dir, `\`) && len(dir) > 1 && !strings.HasSuffix(dir, `:\`) {
		dir = dir[:len(dir)-1]
	}
	return dir, p[i+1:]
}
