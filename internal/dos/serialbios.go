package dos

// serialBIOS makes the attached COM1 look the way a BBS leaves it when it
// starts a door: listed in the BIOS data area (port table at 0040:0000 and
// the serial-port count in the equipment word) and already programmed for
// 38400 bps 8N1. Runtimes such as QuickBASIC's OPEN "COM1:" look the port
// up in the BIOS table, and doors that auto-detect a locked port speed
// read the divisor latch.
func (m *Machine) serialBIOS() {
	c := m.CPU
	n := 1 // ports listed: COM1, or COM1 and COM2
	if m.uart.base == com2Base {
		n = 2
		c.Write16(0x40, 0x02, com2Base)
	}
	if n == 1 {
		c.Write16(0x40, 0x00, m.uart.base)
	}
	eq := c.Read16(0x40, 0x10)
	c.Write16(0x40, 0x10, eq&^0x0E00|uint16(n)<<9)
	m.uart.dll, m.uart.dlm = 3, 0 // 115200 / 3 = 38400 bps
	m.uart.lcr = 0x03             // 8 data bits, no parity, 1 stop bit
}
