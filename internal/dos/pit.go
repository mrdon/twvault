package dos

import "time"

// pitHz is the 8253/8254 programmable interval timer input clock.
const pitHz = 1193182

// pit models channel 0 of the interval timer far enough for two kinds of
// program:
//   - those that reprogram the IRQ0 rate: QuickBASIC's PLAY/SOUND runtime,
//     for example, speeds the timer up 32x and counts its own ticks, so at
//     the default rate its music and pauses would take 32 times too long
//     (the divisor sets timerTick's interval);
//   - those that time short delays by reading the counter (e.g. Borland
//     C's delay()): the count falls continuously from the reload value at
//     pitHz, following the host clock, with latch commands honoured.
type pit struct {
	divisor uint32 // channel 0 reload value; 0 means the BIOS default (65536)
	access  byte   // 1 = low byte, 2 = high byte, 3 (or 0) = low then high
	lo      byte
	haveLo  bool      // a low byte was written; the high byte comes next
	start   time.Time // when the counter was last reloaded
	latched bool
	latch   uint16
	hiNext  bool // next data-port read returns the high byte
}

// count is channel 0's current count.
func (p *pit) count() uint16 {
	if p.start.IsZero() {
		p.start = time.Now()
	}
	period := uint64(p.divisor)
	if period == 0 {
		period = 0x10000
	}
	ticks := uint64(time.Since(p.start).Nanoseconds()) * pitHz / uint64(time.Second)
	return uint16(period - ticks%period)
}

// pitCount is the counter as the program reads it. It follows the host
// clock between ticks, so a journal notes each read.
func (m *Machine) pitCount() uint16 {
	return uint16(m.observe(JPIT, uint32(m.pit.count())))
}

// pitIn reads a timer port; ok is false for ports it doesn't own.
func (m *Machine) pitIn(port uint16) (v uint16, ok bool) {
	p := &m.pit
	switch port {
	case 0x40:
		c := p.latch
		if !p.latched {
			c = m.pitCount()
		}
		if p.hiNext {
			p.hiNext, p.latched = false, false
			return c >> 8, true
		}
		p.hiNext = true
		return c & 0xFF, true
	case 0x41, 0x42:
		return 0, true
	}
	return 0, false
}

// pitOut handles writes to the timer ports. It reports whether the port
// belongs to the timer.
func (m *Machine) pitOut(port uint16, v byte) bool {
	p := &m.pit
	switch port {
	case 0x43:
		if v>>6 != 0 { // channels 1/2 (DRAM refresh, speaker): ignore
			return true
		}
		if a := v >> 4 & 3; a != 0 {
			p.access, p.haveLo = a, false
		} else { // counter latch command
			p.latch, p.latched = m.pitCount(), true
		}
		p.hiNext = false
		return true
	case 0x40:
		switch p.access {
		case 1:
			p.divisor = uint32(v)
		case 2:
			p.divisor = uint32(v) << 8
		default:
			if !p.haveLo {
				p.lo, p.haveLo = v, true
				return true
			}
			p.divisor, p.haveLo = uint32(v)<<8|uint32(p.lo), false
		}
		if p.divisor == 0 || p.divisor == 0x10000 {
			p.divisor = 0
		}
		p.start = time.Now()
		return true
	case 0x41, 0x42:
		return true
	}
	return false
}

// timerInterval is the time between IRQ0s. The BIOS default rate keeps
// the historical 1/18 s spacing.
func (m *Machine) timerInterval() time.Duration {
	if m.pit.divisor == 0 {
		return time.Second / 18
	}
	return time.Duration(float64(m.pit.divisor) / pitHz * float64(time.Second))
}
