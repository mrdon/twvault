package dos

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/mrdon/twvault/internal/cpu"
	"github.com/mrdon/twvault/internal/log"
)

// Owner used for blocks allocated before the PSP segment is known.
const ownerSystem = 0x0008

// exeHeader holds the MZ header fields the loader uses.
type exeHeader struct {
	lastPage, pages, nReloc, hdrParas uint16
	minAlloc, maxAlloc                uint16
	ss, sp, ip, cs, relocOff          uint16
}

func parseEXEHeader(data []byte) (exeHeader, error) {
	if len(data) < 0x1C {
		return exeHeader{}, errors.New("exe header truncated")
	}
	w := func(off int) uint16 { return binary.LittleEndian.Uint16(data[off:]) }
	return exeHeader{
		lastPage: w(0x02), pages: w(0x04), nReloc: w(0x06), hdrParas: w(0x08),
		minAlloc: w(0x0A), maxAlloc: w(0x0C), ss: w(0x0E), sp: w(0x10),
		ip: w(0x14), cs: w(0x16), relocOff: w(0x18),
	}, nil
}

// imageBytes is the size of the load module (file image minus header).
func (h exeHeader) imageBytes() int {
	n := int(h.pages) * 512
	if h.lastPage != 0 {
		n -= 512 - int(h.lastPage)
	}
	return n - int(h.hdrParas)*16
}

// Load loads a .EXE or .COM program (DOS path, resolved via m.FS) with the
// given command tail and environment ("KEY=VALUE" strings), creating its
// environment block and PSP and setting the CPU registers to start it.
func (m *Machine) Load(dosPath, cmdTail string, env []string) error {
	data, err := os.ReadFile(m.FS.Resolve(dosPath))
	if err != nil {
		return fmt.Errorf("load %s: %w", dosPath, err)
	}
	full := m.fullDOSPath(dosPath)
	m.initDOSData()
	envSeg, err := m.buildEnv(env, full)
	if err != nil {
		return err
	}
	isEXE := len(data) >= 2 && (string(data[:2]) == "MZ" || string(data[:2]) == "ZM")
	if isEXE {
		err = m.loadEXE(data)
	} else {
		err = m.loadCOM(data)
	}
	if err != nil {
		m.free(envSeg)
		return err
	}
	m.CPU.Write16(envSeg-1, 1, m.psp)
	m.setMCBName(m.psp, progName(full))
	m.buildPSP(envSeg, cmdTail)
	m.dta = [2]uint16{m.psp, 0x80}
	m.exited = false
	log.Info("loaded program", "path", full, "psp", fmt.Sprintf("%04X", m.psp),
		"cs:ip", fmt.Sprintf("%04X:%04X", m.CPU.S[cpu.CS], m.CPU.IP),
		"ss:sp", fmt.Sprintf("%04X:%04X", m.CPU.S[cpu.SS], m.CPU.R[cpu.SP]))
	return nil
}

// fullDOSPath returns the upper-case absolute DOS path, e.g. C:\TW2002.EXE.
func (m *Machine) fullDOSPath(dosPath string) string {
	return `C:\` + strings.Join(m.FS.normalize(dosPath), `\`)
}

// progName is the MCB name: base file name without extension, max 8 chars.
func progName(full string) string {
	base := full[strings.LastIndexByte(full, '\\')+1:]
	base, _, _ = strings.Cut(base, ".")
	if len(base) > 8 {
		base = base[:8]
	}
	return base
}

// buildEnv allocates and fills the environment block: NUL-terminated
// strings, an extra NUL, the word 0001 and the program's full path.
func (m *Machine) buildEnv(env []string, full string) (uint16, error) {
	var b []byte
	for _, s := range env {
		if s == "" {
			continue
		}
		b = append(b, s...)
		b = append(b, 0)
	}
	b = append(b, 0, 1, 0)
	b = append(b, full...)
	b = append(b, 0)
	if len(b) > 0x8000 {
		return 0, errors.New("environment too large")
	}
	seg, _, ok := m.allocate(uint16((len(b)+15)/16), ownerSystem)
	if !ok {
		return 0, errors.New("no memory for environment")
	}
	m.writeBytes(seg, 0, b)
	return seg, nil
}

// allocProgram allocates the program block like DOS EXEC: as much as
// maxParas (capped to the largest free block), but at least minParas.
func (m *Machine) allocProgram(minParas, maxParas uint32) error {
	largest := m.largestFree()
	want := maxParas
	if uint32(largest) < want {
		want = uint32(largest)
	}
	if want < minParas {
		return fmt.Errorf("insufficient memory: need %d paragraphs, have %d", minParas, largest)
	}
	seg, _, ok := m.allocate(uint16(want), ownerSystem)
	if !ok {
		return errors.New("program allocation failed")
	}
	m.psp = seg
	m.CPU.Write16(seg-1, 1, seg)
	return nil
}

// largestFree returns the size of the largest free memory block.
func (m *Machine) largestFree() uint16 {
	var n uint16
	for _, b := range m.mcbs() {
		if b.owner == 0 && b.size > n {
			n = b.size
		}
	}
	return n
}

func (m *Machine) loadEXE(data []byte) error {
	h, err := parseEXEHeader(data)
	if err != nil {
		return err
	}
	hdrBytes := int(h.hdrParas) * 16
	imgBytes := h.imageBytes()
	if imgBytes < 0 || hdrBytes+imgBytes > len(data) {
		return errors.New("exe image truncated")
	}
	imgParas := uint32(imgBytes+15) / 16
	minParas := 0x10 + imgParas + uint32(h.minAlloc)
	maxParas := 0x10 + imgParas + uint32(h.maxAlloc)
	if maxParas > 0xFFFF {
		maxParas = 0xFFFF
	}
	if minParas > 0xFFFF {
		return errors.New("exe too large")
	}
	if err := m.allocProgram(minParas, maxParas); err != nil {
		return err
	}
	loadSeg := m.psp + 0x10
	c := m.CPU
	copy(c.Mem[cpu.Linear(loadSeg, 0):], data[hdrBytes:hdrBytes+imgBytes])
	if m.StaleRAM != 0 {
		// DOS never cleared the memory it gave a program: the
		// uninitialized data after the image (minAlloc, a compiler's
		// globals and stack) held whatever ran there before. Programs
		// that read a global before setting it saw that, not zeros.
		base := cpu.Linear(loadSeg, 0)
		bss := c.Mem[base+uint32(imgBytes) : base+(imgParas+uint32(h.minAlloc))*16]
		for i := range bss {
			bss[i] = m.StaleRAM
		}
	}
	for i := 0; i < int(h.nReloc); i++ {
		p := int(h.relocOff) + i*4
		if p+4 > len(data) {
			return errors.New("exe relocation table truncated")
		}
		off := binary.LittleEndian.Uint16(data[p:])
		seg := binary.LittleEndian.Uint16(data[p+2:]) + loadSeg
		c.Write16(seg, off, c.Read16(seg, off)+loadSeg)
	}
	m.initRegs()
	c.S[cpu.CS], c.IP = h.cs+loadSeg, h.ip
	c.S[cpu.SS], c.R[cpu.SP] = h.ss+loadSeg, h.sp
	c.R[cpu.SI], c.R[cpu.DI] = h.ip, h.sp
	return nil
}

func (m *Machine) loadCOM(data []byte) error {
	if len(data) > 0xFF00 {
		return errors.New("com file too large")
	}
	if err := m.allocProgram(0x1000, 0xFFFF); err != nil {
		return err
	}
	c := m.CPU
	copy(c.Mem[cpu.Linear(m.psp, 0x100):], data)
	m.initRegs()
	c.S[cpu.CS], c.IP = m.psp, 0x100
	c.S[cpu.SS], c.R[cpu.SP] = m.psp, 0xFFFE
	c.Write16(m.psp, 0xFFFE, 0)
	c.R[cpu.SI], c.R[cpu.DI] = 0x100, 0xFFFE
	return nil
}

// initRegs sets the register state common to .EXE and .COM starts.
func (m *Machine) initRegs() {
	c := m.CPU
	c.R = [8]uint16{}
	c.S[cpu.DS], c.S[cpu.ES] = m.psp, m.psp
	c.R[cpu.DX] = m.psp
	c.Flags = (c.Flags | cpu.FlagIF) &^ (cpu.FlagDF | cpu.FlagTF)
}

// buildPSP fills the 256-byte program segment prefix at m.psp.
func (m *Machine) buildPSP(envSeg uint16, cmdTail string) {
	c := m.CPU
	p := m.psp
	m.writeBytes(p, 0, make([]byte, 256))
	b, _ := m.readMCB(p - 1)
	c.Write8(p, 0x00, 0xCD)
	c.Write8(p, 0x01, 0x20)
	c.Write16(p, 0x02, p+b.size)
	c.Write8(p, 0x05, 0x9A) // CALL FAR to the CP/M-style dispatcher
	c.Write16(p, 0x06, cpmEntryOff)
	c.Write16(p, 0x08, dosDataSeg)
	for i, vec := range []uint16{0x22, 0x23, 0x24} {
		c.Write16(p, 0x0A+uint16(i)*4, c.Read16(0, vec*4))
		c.Write16(p, 0x0C+uint16(i)*4, c.Read16(0, vec*4+2))
	}
	c.Write16(p, 0x16, p)
	jft := []byte{1, 1, 1, 0, 2}
	for i := 0; i < 20; i++ {
		v := byte(0xFF)
		if i < len(jft) {
			v = jft[i]
		}
		c.Write8(p, 0x18+uint16(i), v)
	}
	c.Write16(p, 0x2C, envSeg)
	c.Write16(p, 0x32, 20)
	c.Write16(p, 0x34, 0x18)
	c.Write16(p, 0x36, p)
	c.Write8(p, 0x50, 0xCD)
	c.Write8(p, 0x51, 0x21)
	c.Write8(p, 0x52, 0xCB)

	args := strings.Fields(cmdTail)
	for i, off := range []uint16{0x5C, 0x6C} {
		f := parseFCB(nil, 1)
		if i < len(args) {
			f = parseFCB([]byte(args[i]), 1)
		}
		c.Write8(p, off, f.drive)
		m.writeBytes(p, off+1, f.name[:])
	}

	tail := cmdTail
	if tail != "" && tail[0] != ' ' && tail[0] != '\t' {
		tail = " " + tail
	}
	if len(tail) > 126 {
		tail = tail[:126]
	}
	c.Write8(p, 0x80, byte(len(tail)))
	m.writeBytes(p, 0x81, []byte(tail))
	c.Write8(p, 0x81+uint16(len(tail)), 0x0D)
}
