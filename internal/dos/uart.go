package dos

import (
	"fmt"

	"github.com/mrdon/twvault/internal/log"
)

// uart emulates a 16550 serial port wired to the user's connection: bytes
// the program transmits go to Console.Out, keystrokes from Console.In are
// received data, and carrier detect drops when the input is closed (the
// user disconnected), which door games treat as a hang-up.
type uart struct {
	base uint16
	irq  byte // IRQ line (4 for COM1, 3 for COM2)

	ier, lcr, mcr, scr byte
	dll, dlm           byte
	rbr                byte
	rbrFull            bool
	threPending        bool // THR-empty interrupt waiting to be seen
	// modem makes the port a terminal's modem line (AttachTerminal):
	// received data comes at line speed, one byte per rxGap
	// instructions (an interrupt handler that reads until the port is
	// empty must not swallow the whole backlog at once), and is held
	// back while the program drops RTS (hardware flow control).
	modem  bool
	nextRx uint64 // instruction count when the next byte may arrive
	// onDTR is called the first time the program raises DTR.
	onDTR func()
}

// rxGap is how many instructions a modem line takes to deliver a byte.
const rxGap = 400

// AttachSerial wires COM1 (base 0x3F8, IRQ4) to the console. The DOS and
// BIOS console then become a disconnected local sysop screen/keyboard.
func (m *Machine) AttachSerial() { m.attachSerialPort(1) }

const (
	com1Base = 0x3F8
	com2Base = 0x2F8
)

// attachSerialPort is AttachSerial on COM1 or COM2 (base 0x2F8, IRQ3).
func (m *Machine) attachSerialPort(com int) {
	m.uart = &uart{base: com1Base, irq: 4}
	if com == 2 {
		m.uart = &uart{base: com2Base, irq: 3}
	}
	m.serialBIOS()
	m.local = Console{In: NewInput()}
}

func (u *uart) owns(port uint16) bool { return port >= u.base && port < u.base+8 }

// fill moves the next keystroke into the receive buffer.
func (m *Machine) uartFill() {
	u := m.uart
	if u.rbrFull {
		return
	}
	if u.modem && (u.mcr&0x02 == 0 || m.CPU.Cycles < u.nextRx) {
		return
	}
	if b, ok := m.Console.In.get(); ok {
		u.rbr, u.rbrFull = b, true
	}
}

func (m *Machine) carrier() bool {
	if m.Console.In == nil {
		return false
	}
	if !m.Console.In.closedSeen() {
		return true
	}
	_, pending := m.Console.In.peek()
	return pending || m.uart.rbrFull
}

// uartIn handles a read from one of the port's registers.
func (m *Machine) uartIn(port uint16) byte {
	u := m.uart
	dlab := u.lcr&0x80 != 0
	switch port - u.base {
	case 0:
		if dlab {
			return u.dll
		}
		// Reading RBR with no data waiting returns the stale byte; it
		// must not pull the next keystroke (programs often read RBR
		// speculatively, e.g. to clear the port).
		b := u.rbr
		if u.rbrFull {
			u.rbrFull = false
			u.nextRx = m.CPU.Cycles + rxGap
			m.idle.active()
			if m.TraceInts {
				log.Debug("rx", "byte", fmt.Sprintf("%q", b))
			}
		}
		return b
	case 1:
		if dlab {
			return u.dlm
		}
		return u.ier
	case 2:
		return m.uartIIR(true)
	case 3:
		return u.lcr
	case 4:
		return u.mcr
	case 5:
		m.uartFill()
		lsr := byte(0x60) // transmitter empty
		if u.rbrFull {
			lsr |= 0x01
		} else {
			m.idle.poll(m.Console.In)
		}
		return lsr
	case 6:
		msr := byte(0x30) // CTS, DSR
		if m.carrier() {
			msr |= 0x80
		}
		return msr
	case 7:
		return u.scr
	}
	return 0xFF
}

// uartOut handles a write to one of the port's registers.
func (m *Machine) uartOut(port uint16, v byte) {
	u := m.uart
	dlab := u.lcr&0x80 != 0
	switch port - u.base {
	case 0:
		if dlab {
			u.dll = v
			return
		}
		if m.Console.Out != nil {
			m.Console.Out.Write([]byte{v})
		}
		if m.TraceInts && log.Enabled() {
			log.Debug("tx", "byte", fmt.Sprintf("%q", v))
		}
		u.threPending = true
		m.idle.active()
	case 1:
		if dlab {
			u.dlm = v
			return
		}
		if v&0x02 != 0 && u.ier&0x02 == 0 {
			u.threPending = true // enabling THRE interrupt fires immediately
		}
		u.ier = v & 0x0F
	case 2: // FCR: FIFO control, nothing to do
	case 3:
		u.lcr = v
	case 4:
		if v&0x01 != 0 && u.onDTR != nil {
			u.onDTR()
			u.onDTR = nil
		}
		u.mcr = v
	case 7:
		u.scr = v
	}
}

// uartIIR computes the interrupt identification register; reading it
// acknowledges a THR-empty interrupt.
func (m *Machine) uartIIR(ack bool) byte {
	u := m.uart
	m.uartFill()
	switch {
	case u.ier&0x01 != 0 && u.rbrFull:
		return 0x04
	case u.ier&0x02 != 0 && u.threPending:
		if ack {
			u.threPending = false
		}
		return 0x02
	}
	return 0x01
}

// uartIRQ reports whether the port is asserting its interrupt line.
func (m *Machine) uartIRQ() bool {
	u := m.uart
	if u == nil || u.mcr&0x08 == 0 { // OUT2 gates the IRQ line
		return false
	}
	return m.uartIIR(false) != 0x01
}

// pic is a minimal 8259 interrupt controller: an interrupt mask and an
// in-service flag per IRQ, cleared by a (non-specific) EOI.
type pic struct {
	imr       byte
	inService byte
}

func (m *Machine) picOut(port uint16, v byte) bool {
	switch port {
	case 0x20:
		if v&0x20 != 0 { // EOI: clear highest-priority in-service IRQ
			for i := byte(0); i < 8; i++ {
				if m.pic.inService&(1<<i) != 0 {
					m.pic.inService &^= 1 << i
					break
				}
			}
		}
		return true
	case 0x21:
		m.pic.imr = v
		return true
	}
	return false
}

// checkIRQ delivers a pending serial interrupt if the guest can take it.
func (m *Machine) checkIRQ() {
	u := m.uart
	if u == nil || m.CPU.Flags&0x0200 == 0 {
		return
	}
	bit := byte(1) << u.irq
	if !m.uartIRQ() {
		return
	}
	if m.pic.imr&bit != 0 || m.pic.inService&bit != 0 {
		if m.TraceInts {
			log.Debug("irq blocked", "imr", m.pic.imr, "isr", m.pic.inService)
		}
		return
	}
	vec := 8 + u.irq
	if !m.vectorHooked(vec) {
		return
	}
	if m.TraceInts {
		log.Debug("irq", "vec", fmt.Sprintf("%02X", vec))
	}
	m.pic.inService |= bit
	m.CPU.Interrupt(vec)
}
