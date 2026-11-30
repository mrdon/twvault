package dos

import (
	"fmt"

	"github.com/mrdon/twvault/internal/cpu"
	"github.com/mrdon/twvault/internal/log"
)

// int21 dispatches DOS services to the console, file and process groups.
// Each group returns true if it handled the function in AH.
func (m *Machine) int21() {
	c := m.CPU
	ah := c.AH()
	if m.int21Console(ah) || m.int21File(ah) || m.int21Process(ah) {
		return
	}
	log.Warn("unhandled int21", "ah", fmt.Sprintf("%02X", ah), "ax", fmt.Sprintf("%04X", c.R[cpu.AX]))
	c.R[cpu.AX] = 1 // invalid function
	c.SetCF(true)
}

// dosError sets CF and AX to a DOS error code.
func (m *Machine) dosError(code uint16) {
	m.CPU.R[cpu.AX] = code
	m.CPU.SetCF(true)
}

// dosOK clears CF.
func (m *Machine) dosOK() { m.CPU.SetCF(false) }

// asciiz reads a NUL-terminated string at seg:off.
func (m *Machine) asciiz(seg, off uint16) string {
	var b []byte
	for i := 0; i < 256; i++ {
		ch := m.CPU.Read8(seg, off+uint16(i))
		if ch == 0 {
			break
		}
		b = append(b, ch)
	}
	return string(b)
}

// writeBytes copies p into guest memory at seg:off.
func (m *Machine) writeBytes(seg, off uint16, p []byte) {
	for i, b := range p {
		m.CPU.Write8(seg, off+uint16(i), b)
	}
}

// readBytes copies n bytes from guest memory at seg:off.
func (m *Machine) readBytes(seg, off uint16, n int) []byte {
	out := make([]byte, n)
	for i := range out {
		out[i] = m.CPU.Read8(seg, off+uint16(i))
	}
	return out
}
