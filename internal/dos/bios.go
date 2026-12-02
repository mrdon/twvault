package dos

import (
	"fmt"
	"time"

	"github.com/mrdon/twvault/internal/cpu"
	"github.com/mrdon/twvault/internal/log"
)

const ticksPerSecond = 1193182.0 / 65536.0

func stubOff(n byte) uint16 { return uint16(n) * 8 }

// initBIOS fills the IVT with host stubs and sets up the BIOS data area.
func (m *Machine) initBIOS() {
	c := m.CPU
	for i := 0; i < 256; i++ {
		n := byte(i)
		off := stubOff(n)
		c.Write8(stubSeg, off, cpu.TrapOpcode)
		c.Write8(stubSeg, off+1, n)
		switch n {
		case 0x08, 0x1C:
			c.Write8(stubSeg, off+2, 0xCF) // IRET: preserve caller flags
		default:
			c.Write8(stubSeg, off+2, 0xCA) // RETF 2: return our flags (CF/ZF results)
			c.Write16(stubSeg, off+3, 2)
		}
		c.Write16(0, uint16(n)*4, off)
		c.Write16(0, uint16(n)*4+2, stubSeg)
	}
	c.Write8(stubSeg, 0xFFFE, 0xFC) // model byte: AT
	copy(c.Mem[cpu.Linear(stubSeg, 0xFFF5):], "01/01/92")

	// BIOS data area
	c.Write16(0x40, 0x10, 0x0021) // equipment: 80x25 colour
	c.Write16(0x40, 0x13, 640)
	c.Write16(0x40, 0x1A, 0x1E) // keyboard buffer head/tail (empty)
	c.Write16(0x40, 0x1C, 0x1E)
	c.Write16(0x40, 0x80, 0x1E)
	c.Write16(0x40, 0x82, 0x3E)
	c.Write8(0x40, 0x49, 3) // video mode
	c.Write16(0x40, 0x4A, 80)
	c.Write16(0x40, 0x4C, 4096)
	c.Write16(0x40, 0x63, 0x3D4)
	c.Write8(0x40, 0x84, 24)
	c.Write16(0x40, 0x85, 16)
	m.lastTick = time.Now()
	m.updateTicks()
}

// biosTicks is the BIOS tick count since midnight at now.
func biosTicks(now time.Time) uint32 {
	midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	return uint32(now.Sub(midnight).Seconds() * ticksPerSecond)
}

func (m *Machine) updateTicks() {
	t := biosTicks(m.clock)
	m.CPU.Write16(0x40, 0x6C, uint16(t))
	m.CPU.Write16(0x40, 0x6E, uint16(t>>16))
}

// timerTick runs between instruction batches. When a timer interval has
// passed it reads the clock (Now), advances the BIOS tick counter,
// delivers IRQ0 to guest code that hooked INT 08h or 1Ch, and reports
// true. A journal notes each tick, and a replay ticks where it did.
func (m *Machine) timerTick() bool {
	if m.Replaying() {
		now, ok := m.replayTick()
		if !ok {
			return false
		}
		m.clock = now
	} else {
		wall := time.Now()
		if wall.Sub(m.lastTick) < m.timerInterval() {
			return false
		}
		m.lastTick = wall
		m.clock = wall.Add(m.clockOff).In(m.loc)
		if m.jr != nil {
			m.jr.put(JournalEvent{Kind: JTick, At: m.CPU.Cycles, Time: m.clock.UnixNano(), Val: m.ipCheck()})
		}
	}
	m.updateTicks()
	c := m.CPU
	if c.Flags&cpu.FlagIF != 0 && (m.vectorHooked(0x08) || m.vectorHooked(0x1C)) {
		c.Interrupt(0x08)
	}
	return true
}

func (m *Machine) vectorHooked(n byte) bool {
	c := m.CPU
	return c.Read16(0, uint16(n)*4+2) != stubSeg || c.Read16(0, uint16(n)*4) != stubOff(n)
}

func (m *Machine) int08() {
	if m.vectorHooked(0x1C) {
		m.CPU.Interrupt(0x1C)
	}
}

func bcd(v int) byte { return byte(v/10<<4 | v%10) }

func (m *Machine) int1A() {
	c := m.CPU
	now := m.clock
	switch c.AH() {
	case 0x00:
		t := biosTicks(now)
		c.R[cpu.CX], c.R[cpu.DX] = uint16(t>>16), uint16(t)
		c.SetAL(0)
	case 0x02:
		c.SetReg8(5, bcd(now.Hour())) // CH
		c.SetReg8(1, bcd(now.Minute()))
		c.SetReg8(6, bcd(now.Second())) // DH
		c.SetCF(false)
	case 0x04:
		c.SetReg8(5, bcd(now.Year()/100))
		c.SetReg8(1, bcd(now.Year()%100))
		c.SetReg8(6, bcd(int(now.Month())))
		c.SetReg8(2, bcd(now.Day()))
		c.SetCF(false)
	default:
		c.SetCF(true)
	}
}

// int16 is the BIOS keyboard. Keystrokes come from the console input;
// keys queued as BIOS key words (a local keyboard) carry their real scan
// codes, plain bytes get one made up by keyWord.
func (m *Machine) int16() {
	c := m.CPU
	in := m.local.In
	switch c.AH() {
	case 0x00, 0x10:
		k, ok := in.getKey()
		if !ok {
			m.videoSyncCursor()
			// Re-run this trap after waiting so the run loop keeps ticking.
			c.IP -= 2
			if !m.idle.blocked(m.Console.In) && !m.waitedTooLong() {
				m.idle.wait(m.Console.In, 20*time.Millisecond)
			}
			return
		}
		m.idle.reset()
		c.R[cpu.AX] = biosKey(k, c.AH())
	case 0x01, 0x11:
		k, ok := in.peekKey()
		if !ok {
			m.videoSyncCursor()
			m.idle.poll(m.Console.In)
			c.SetZF(true)
			return
		}
		c.R[cpu.AX] = biosKey(k, c.AH())
		c.SetZF(false)
	case 0x02, 0x12:
		c.SetAL(0)
		if c.AH() == 0x12 {
			c.SetAH(0)
		}
	default:
		log.Debug("int16 unhandled", "ah", fmt.Sprintf("%02X", c.AH()))
	}
}
