package dos

import (
	"encoding/binary"
	"os"

	"github.com/mrdon/twvault/internal/cpu"
	"github.com/mrdon/twvault/internal/log"
)

// int21LoadOverlay implements AX=4B03h: load a program image into memory
// the caller already owns, without creating a PSP or running it. ES:BX
// points at {load segment, relocation factor}. QuickBASIC's runtime
// (BRUN30) uses it for RUN "PROG.EXE", chaining to another compiled
// program that shares the resident runtime.
func (m *Machine) int21LoadOverlay() {
	c := m.CPU
	name := m.asciiz(c.S[cpu.DS], c.R[cpu.DX])
	loadSeg := c.Read16(c.S[cpu.ES], c.R[cpu.BX])
	reloc := c.Read16(c.S[cpu.ES], c.R[cpu.BX]+2)
	data, err := os.ReadFile(m.FS.Resolve(name))
	if err != nil {
		m.dosError(errFileNotFound)
		return
	}
	img, relocs := data, []byte(nil)
	if len(data) >= 2 && (string(data[:2]) == "MZ" || string(data[:2]) == "ZM") {
		h, err := parseEXEHeader(data)
		hdr := int(h.hdrParas) * 16
		end := hdr + h.imageBytes()
		rEnd := int(h.relocOff) + int(h.nReloc)*4
		if err != nil || end > len(data) || end < hdr || rEnd > len(data) {
			m.dosError(0x0B) // invalid format
			return
		}
		img, relocs = data[hdr:end], data[h.relocOff:rEnd]
	}
	base := cpu.Linear(loadSeg, 0)
	if int(base)+len(img) > memTopSeg*16 {
		m.dosError(errNoMemory)
		return
	}
	copy(c.Mem[base:], img)
	for i := 0; i+4 <= len(relocs); i += 4 {
		off := binary.LittleEndian.Uint16(relocs[i:])
		seg := binary.LittleEndian.Uint16(relocs[i+2:]) + loadSeg
		c.Write16(seg, off, c.Read16(seg, off)+reloc)
	}
	log.Debug("load overlay", "path", name, "seg", loadSeg, "reloc", reloc, "bytes", len(img))
	c.R[cpu.AX] = 0
	m.dosOK()
}
