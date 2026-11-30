package dos

import (
	"fmt"
	"time"

	"github.com/mrdon/twvault/internal/cpu"
	"github.com/mrdon/twvault/internal/log"
)

// INT 14h serial services on COM1: plain BIOS functions 00h-03h whenever a
// serial port is attached, plus a FOSSIL driver (FSC-0015, revision 5, the
// interface of X00/BNU) after AttachFossil. Both talk to the same player
// connection as the emulated UART.

const (
	fossilRev    = 5
	fossilMaxFn  = 0x1B
	fossilBufLen = 4096 // advertised ring buffer sizes (input and output)

	// The FOSSIL gets its own INT 14h stub in the host segment so its
	// signature fits: 1954h at vector+6 and the max function at vector+8.
	fossilStubOff = 0x0E00
	fossilTickOff = 0x0E20 // generated timer tick chain routine
	fossilIDOff   = 0x0E60 // driver ident string (function 1Bh)
	fossilMaxTick = 8

	biosSerialTimeout = 500 * time.Millisecond
)

const fossilIdent = "tw FOSSIL driver (FSC-0015 rev 5)"

// comState is the INT 14h state for COM1.
type comState struct {
	fossil    bool // FOSSIL services installed (AttachFossil)
	active    bool // FOSSIL initialised on port 0 (AH=04h/1Ch)
	dtrLow    bool // DTR lowered (hung up)
	baud      byte // last AH=00h parameter byte
	flow      byte
	ctrlCheck bool // ^C/^K checking enabled (AH=10h)
	ctrlHit   bool
	txOff     bool   // transmitter disabled (AH=10h bit 1)
	held      []byte // output held while the transmitter is off
	watchdog  bool
	brk       bool
	ticks     [][2]uint16 // timer tick chain entries (seg, off)
	old1C     [2]uint16   // INT 1Ch vector the tick chain jumps to
	deadline  time.Time   // BIOS AH=02h receive timeout
}

// AttachFossil installs a FOSSIL driver on COM1 backed by the player's
// connection. The emulated UART is attached too (both read the same input),
// so the DOS and BIOS console become the local sysop console.
func (m *Machine) AttachFossil() {
	if m.uart == nil {
		m.AttachSerial()
	}
	c := m.CPU
	m.com = comState{fossil: true, baud: 0x23}
	stub := []byte{cpu.TrapOpcode, 0x14, 0xCA, 0x02, 0x00, 0x90, 0x54, 0x19, fossilMaxFn}
	m.writeBytes(stubSeg, fossilStubOff, stub)
	m.writeBytes(stubSeg, fossilIDOff, append([]byte(fossilIdent), 0))
	c.Write16(0, 0x14*4, fossilStubOff)
	c.Write16(0, 0x14*4+2, stubSeg)
}

// int14 dispatches INT 14h. Without a serial port it does nothing.
func (m *Machine) int14() {
	c := m.CPU
	if m.uart == nil {
		return
	}
	ah := c.AH()
	if !fossilPollFn(ah) {
		m.idle.active()
	}
	if !m.com.fossil || (!m.com.active && ah <= 0x03) {
		m.biosSerial(ah)
		return
	}
	if m.com.watchdog && !m.dcd() {
		log.Info("fossil watchdog: carrier lost, ending program")
		m.exit(0)
		return
	}
	if m.fossilComm(ah) || m.fossilLocal(ah) {
		return
	}
	log.Debug("fossil unhandled", "ah", fmt.Sprintf("%02X", ah))
}

// fossilPollFn reports whether a FOSSIL function is one a program calls in
// a loop while waiting for input; those manage the idle tracker themselves.
func fossilPollFn(ah byte) bool {
	switch ah {
	case 0x02, 0x03, 0x0C, 0x0D, 0x0E, 0x10, 0x18:
		return true
	}
	return false
}

// portArg reports whether DX names our port (0) or the 00FFh "do nothing,
// succeed" pseudo-port.
func (m *Machine) portArg() (port0, dummy bool) {
	dx := m.CPU.R[cpu.DX]
	return dx == 0, dx == 0x00FF
}

// biosSerial implements the IBM PC BIOS serial functions 00h-03h.
func (m *Machine) biosSerial(ah byte) {
	c := m.CPU
	if port0, _ := m.portArg(); !port0 {
		if ah <= 0x03 {
			c.R[cpu.AX] = 0x8000 // timeout: no such port
		}
		return
	}
	switch ah {
	case 0x00: // initialise port (AL = parameters)
		m.com.baud = c.AL()
		c.R[cpu.AX] = m.serialStatus()
	case 0x01: // send AL; AH = line status
		m.serialTx([]byte{c.AL()})
		c.SetAH(byte(m.serialStatus() >> 8))
	case 0x02: // receive into AL; AH = line errors, bit 7 = timeout
		if b, ok := m.serialGet(); ok {
			m.com.deadline = time.Time{}
			m.idle.active()
			c.R[cpu.AX] = uint16(b)
			return
		}
		now := time.Now()
		if m.com.deadline.IsZero() {
			m.com.deadline = now.Add(biosSerialTimeout)
		}
		if now.Before(m.com.deadline) && m.dcd() {
			m.retry()
			return
		}
		m.com.deadline = time.Time{}
		c.SetAH(0x80 | byte(m.serialStatus()>>8)&0x60)
	case 0x03:
		c.R[cpu.AX] = m.statusPoll()
	}
}

// fossilComm handles the communications functions. It reports whether ah
// was one of them.
func (m *Machine) fossilComm(ah byte) bool {
	c := m.CPU
	f := &m.com
	port0, dummy := m.portArg()
	switch ah {
	case 0x04, 0x1C: // initialise
		if !port0 && !dummy {
			return true // no FOSSIL on that port: AX unchanged
		}
		if port0 {
			f.active, f.dtrLow = true, false
			f.ctrlCheck, f.ctrlHit, f.txOff, f.held, f.flow, f.brk = false, false, false, nil, 0, false
		}
		c.R[cpu.AX] = 0x1954
		c.R[cpu.BX] = fossilRev<<8 | fossilMaxFn
		log.Debug("fossil init", "port", c.R[cpu.DX])
		return true
	case 0x07: // timer tick parameters
		c.R[cpu.AX] = 18<<8 | 0x1C
		c.R[cpu.DX] = 55
		return true
	case 0x16:
		m.fossilTickChain()
		return true
	case 0x1B:
		m.fossilInfo()
		return true
	}
	if !port0 {
		return m.fossilNoPort(ah, dummy)
	}
	switch ah {
	case 0x00: // set baud rate
		f.baud = c.AL()
		c.R[cpu.AX] = m.serialStatus()
	case 0x01: // transmit with wait
		m.serialTx([]byte{c.AL()})
		c.R[cpu.AX] = m.serialStatus()
	case 0x02: // receive with wait
		b, ok := m.serialGet()
		switch {
		case ok:
			m.idle.active()
			c.R[cpu.AX] = uint16(b)
		case !m.dcd():
			c.R[cpu.AX] = 0 // the caller hung up: nothing will ever arrive
			m.idle.poll(m.Console.In)
		default:
			m.retry()
		}
	case 0x03:
		c.R[cpu.AX] = m.statusPoll()
	case 0x05: // deinitialise (DTR unaffected)
		f.active = false
	case 0x06: // raise/lower DTR
		low := c.AL()&1 == 0
		if low && !f.dtrLow {
			log.Info("fossil: DTR lowered (hang up)")
		}
		f.dtrLow = low
	case 0x08: // flush output: everything is written immediately
	case 0x09: // purge output
		f.held = nil
	case 0x0A: // purge input
		for {
			if _, ok := m.serialGet(); !ok {
				break
			}
		}
	case 0x0B: // transmit no wait
		m.serialTx([]byte{c.AL()})
		c.R[cpu.AX] = 1
	case 0x0C: // peek
		if b, ok := m.serialPeek(); ok {
			c.R[cpu.AX] = uint16(b)
		} else {
			m.idle.poll(m.Console.In)
			c.R[cpu.AX] = 0xFFFF
		}
	case 0x0F:
		f.flow = c.AL()
	case 0x10: // ^C/^K checking and transmitter on/off
		m.serialPeek() // swallow a pending ^C/^K under the old setting
		f.ctrlCheck = c.AL()&1 != 0
		f.txOff = c.AL()&2 != 0
		if !f.txOff && len(f.held) > 0 {
			held := f.held
			f.held = nil
			m.serialTx(held)
		}
		c.R[cpu.AX] = 0
		if f.ctrlHit {
			c.R[cpu.AX] = 1
			f.ctrlHit = false
		}
		m.idle.poll(m.Console.In)
	case 0x14:
		f.watchdog = c.AL() == 1
	case 0x18:
		m.fossilReadBlock()
	case 0x19:
		m.fossilWriteBlock()
	case 0x1A:
		f.brk = c.AL() == 1
	default:
		return false
	}
	return true
}

// fossilNoPort answers a port function for a port that isn't connected
// (dummy: the 00FFh pseudo-port, which always succeeds).
func (m *Machine) fossilNoPort(ah byte, dummy bool) bool {
	c := m.CPU
	switch ah {
	case 0x00, 0x01, 0x02, 0x03:
		c.R[cpu.AX] = 0
	case 0x0B:
		c.R[cpu.AX] = 0
		if dummy {
			c.R[cpu.AX] = 1
		}
	case 0x0C:
		c.R[cpu.AX] = 0xFFFF
	case 0x10, 0x18:
		c.R[cpu.AX] = 0
	case 0x19:
		c.R[cpu.AX] = 0
		if dummy {
			c.R[cpu.AX] = c.R[cpu.CX]
		}
	case 0x05, 0x06, 0x08, 0x09, 0x0A, 0x0F, 0x14, 0x1A:
	default:
		return false
	}
	return true
}

func (m *Machine) fossilReadBlock() {
	c := m.CPU
	es, di, n := c.S[cpu.ES], c.R[cpu.DI], c.R[cpu.CX]
	var got uint16
	for got < n {
		b, ok := m.serialGet()
		if !ok {
			break
		}
		c.Write8(es, di+got, b)
		got++
	}
	if got == 0 {
		m.idle.poll(m.Console.In)
	} else {
		m.idle.active()
	}
	c.R[cpu.AX] = got
}

func (m *Machine) fossilWriteBlock() {
	c := m.CPU
	n := c.R[cpu.CX]
	m.serialTx(m.readBytes(c.S[cpu.ES], c.R[cpu.DI], int(n)))
	c.R[cpu.AX] = n
}

// dcd is the carrier detect the program sees: the player is connected and
// the program hasn't dropped DTR to hang up.
func (m *Machine) dcd() bool {
	return m.uart != nil && m.carrier() && !m.com.dtrLow
}

// serialStatus is the FOSSIL/BIOS status word: AH line status (data ready,
// THRE, TSRE), AL modem status (DCD, DSR, CTS; bit 3 always set).
func (m *Machine) serialStatus() uint16 {
	ah := uint16(0x60)
	if _, ok := m.serialPeek(); ok {
		ah |= 0x01
	}
	al := uint16(0x38)
	if m.dcd() {
		al |= 0x80
	}
	return ah<<8 | al
}

// statusPoll is serialStatus for a program polling for input: an empty
// result counts towards idle throttling.
func (m *Machine) statusPoll() uint16 {
	s := m.serialStatus()
	if s&0x0100 == 0 {
		m.idle.poll(m.Console.In)
	}
	return s
}

func (m *Machine) serialTx(p []byte) {
	if m.com.txOff {
		m.com.held = append(m.com.held, p...)
		return
	}
	if m.Console.Out != nil && len(p) > 0 {
		m.Console.Out.Write(p)
	}
}

// serialPeek returns the next received byte without consuming it. A byte
// already latched in the UART's receive register comes first. With ^C/^K
// checking on, those keys are swallowed and only set the flag.
func (m *Machine) serialPeek() (byte, bool) {
	u := m.uart
	for {
		var b byte
		var ok bool
		switch {
		case u.rbrFull:
			b, ok = u.rbr, true
		case m.Console.In != nil:
			b, ok = m.Console.In.peek()
		}
		if !ok {
			return 0, false
		}
		if m.com.ctrlCheck && (b == 0x03 || b == 0x0B) {
			m.com.ctrlHit = true
			m.serialDrop()
			continue
		}
		return b, true
	}
}

func (m *Machine) serialGet() (byte, bool) {
	b, ok := m.serialPeek()
	if ok {
		m.serialDrop()
	}
	return b, ok
}

func (m *Machine) serialDrop() {
	if m.uart.rbrFull {
		m.uart.rbrFull = false
		return
	}
	m.Console.In.get()
}

// buffered is the number of queued keystrokes.
func (in *Input) buffered() int {
	in.mu.Lock()
	defer in.mu.Unlock()
	return len(in.buf)
}
