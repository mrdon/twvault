package dos

import (
	"fmt"

	"github.com/mrdon/twvault/internal/cpu"
	"github.com/mrdon/twvault/internal/log"
)

// The mouse driver (INT 33h, as MOUSE.COM installed it) is there for
// programs on the local screen (AttachLocalScreen), whose user has a real
// mouse: the terminal reports it (xterm SGR mouse mode, which the driver
// turns on when a program resets it) and KeyDecoder queues it on the
// keyboard Input, like the PS/2 port beside the keyboard. Programs on the
// player's connection see no mouse, as a door never did.
//
// In text mode the driver draws its cursor into video memory, as the real
// one did: the cell under it is ANDed with the screen mask and XORed with
// the cursor mask (by default inverting its colours), and restored when
// the cursor moves or is hidden. Positions are in pixels, 8 per column
// and row, on a 640x200 screen.

// MouseEvent is the terminal's mouse: the cell it is over (0-based) and
// the buttons held (bit 0 left, bit 1 right, bit 2 middle).
type MouseEvent struct {
	Col, Row int
	Buttons  byte
}

// Terminal mouse reporting: on with any-motion tracking in SGR form, and
// off again (part of LocalScreenReset).
const (
	mouseReportOn  = "\x1b[?1003h\x1b[?1006h"
	mouseReportOff = "\x1b[?1003l\x1b[?1006l"
)

type mouseState struct {
	installed bool
	shown     int // the cursor shows while this is 0 (starts at -1)
	x, y      int
	buttons   byte
	press     [3]mouseCount
	release   [3]mouseCount
	minX      int
	maxX      int
	minY      int
	maxY      int
	scrMask   uint16
	curMask   uint16
	// drawn is where the cursor is drawn (a video memory offset) and the
	// cell it replaced, so it can be restored.
	drawn    bool
	drawAt   uint32
	under    uint16
	reported bool // the terminal was asked to report the mouse
}

type mouseCount struct {
	n    int
	x, y int
}

func (m *Machine) mouseReset() {
	m.mouseHide()
	r := m.mouse.reported
	m.mouse = mouseState{installed: true, shown: -1, x: 320, y: 96,
		maxX: 639, maxY: 199, scrMask: 0x77FF, curMask: 0x7700, reported: r}
	if !m.mouse.reported && m.scrape != nil && m.scrape.direct {
		m.scrape.buf = append(m.scrape.buf, mouseReportOn...)
		m.mouse.reported = true
	}
}

// int33 is the mouse driver.
func (m *Machine) int33() {
	c := m.CPU
	if m.NoMouse || m.scrape == nil || !m.scrape.direct || m.local.In == nil {
		c.R[cpu.AX] = 0 // no mouse on a door's connection
		return
	}
	ms := &m.mouse
	fn := c.R[cpu.AX]
	if !ms.installed && fn != 0x00 && fn != 0x21 {
		return
	}
	m.mouseSync()
	switch fn {
	case 0x00, 0x21: // reset (hardware / software)
		m.mouseReset()
		c.R[cpu.AX] = 0xFFFF
		c.R[cpu.BX] = 2
	case 0x01: // show cursor
		if ms.shown < 0 {
			ms.shown++
		}
		m.mouseDraw()
	case 0x02: // hide cursor
		ms.shown--
		m.mouseHide()
	case 0x03: // position and buttons
		c.R[cpu.BX] = uint16(ms.buttons)
		c.R[cpu.CX], c.R[cpu.DX] = uint16(ms.x), uint16(ms.y)
		m.idle.poll(m.Console.In)
	case 0x04: // set position
		ms.x, ms.y = m.mouseClamp(int(int16(c.R[cpu.CX])), int(int16(c.R[cpu.DX])))
		m.mouseDraw()
	case 0x05, 0x06: // button press / release information
		cs := &ms.press
		if fn == 0x06 {
			cs = &ms.release
		}
		b := c.R[cpu.BX]
		c.R[cpu.AX] = uint16(ms.buttons)
		if b < 3 {
			k := &cs[b]
			c.R[cpu.BX], c.R[cpu.CX], c.R[cpu.DX] = uint16(k.n), uint16(k.x), uint16(k.y)
			k.n = 0
		}
		m.idle.poll(m.Console.In)
	case 0x07: // horizontal range
		ms.minX, ms.maxX = minMax(int(int16(c.R[cpu.CX])), int(int16(c.R[cpu.DX])))
		ms.x, ms.y = m.mouseClamp(ms.x, ms.y)
	case 0x08: // vertical range
		ms.minY, ms.maxY = minMax(int(int16(c.R[cpu.CX])), int(int16(c.R[cpu.DX])))
		ms.x, ms.y = m.mouseClamp(ms.x, ms.y)
	case 0x0A: // text cursor: software, with these masks
		if c.R[cpu.BX] == 0 {
			m.mouseHide()
			ms.scrMask, ms.curMask = c.R[cpu.CX], c.R[cpu.DX]
			m.mouseDraw()
		}
	case 0x0B: // motion counters: the terminal reports cells, not mickeys
		c.R[cpu.CX], c.R[cpu.DX] = 0, 0
	case 0x0F, 0x13, 0x1A, 0x1D: // mickey ratio, speed, sensitivity, page
	case 0x1B: // get sensitivity
		c.R[cpu.BX], c.R[cpu.CX], c.R[cpu.DX] = 50, 50, 50
	case 0x24: // driver version, type and IRQ
		c.R[cpu.BX] = 0x0626 // 6.26
		c.R[cpu.CX] = 0x0400 // PS/2, no IRQ to report
	default:
		log.Debug("unhandled mouse call", "ax", fmt.Sprintf("%04X", fn))
	}
}

func minMax(a, b int) (int, int) {
	if a > b {
		return b, a
	}
	return a, b
}

func (m *Machine) mouseClamp(x, y int) (int, int) {
	ms := &m.mouse
	return min(max(x, ms.minX), ms.maxX), min(max(y, ms.minY), ms.maxY)
}

// mouseSync takes in what the terminal reported since the last call.
func (m *Machine) mouseSync() {
	ms := &m.mouse
	if !ms.installed || m.local.In == nil {
		return
	}
	evs := m.local.In.takeMouse()
	if len(evs) == 0 {
		return
	}
	for _, e := range evs {
		ms.x, ms.y = m.mouseClamp(e.Col*8, e.Row*8)
		for b := 0; b < 3; b++ {
			bit := byte(1) << b
			switch {
			case e.Buttons&bit != 0 && ms.buttons&bit == 0:
				ms.press[b] = mouseCount{ms.press[b].n + 1, ms.x, ms.y}
			case e.Buttons&bit == 0 && ms.buttons&bit != 0:
				ms.release[b] = mouseCount{ms.release[b].n + 1, ms.x, ms.y}
			}
		}
		ms.buttons = e.Buttons
	}
	m.idle.active()
	m.mouseDraw()
}

// mouseDraw puts the cursor where the mouse is, if it shows.
func (m *Machine) mouseDraw() {
	ms := &m.mouse
	if ms.shown < 0 {
		m.mouseHide()
		return
	}
	at := cpu.Linear(scrSeg, 0) + uint32((ms.y/8)*scrCols+ms.x/8)*2
	if ms.drawn && ms.drawAt == at {
		return
	}
	m.mouseHide()
	c := m.CPU
	cell := uint16(c.Mem[at]) | uint16(c.Mem[at+1])<<8
	ms.under, ms.drawAt, ms.drawn = cell, at, true
	v := cell&ms.scrMask ^ ms.curMask
	c.Mem[at], c.Mem[at+1] = byte(v), byte(v>>8)
}

// mouseHide restores the cell under the cursor, unless the program has
// since drawn over it.
func (m *Machine) mouseHide() {
	ms := &m.mouse
	if !ms.drawn {
		return
	}
	ms.drawn = false
	c := m.CPU
	v := ms.under&ms.scrMask ^ ms.curMask
	if c.Mem[ms.drawAt] == byte(v) && c.Mem[ms.drawAt+1] == byte(v>>8) {
		c.Mem[ms.drawAt], c.Mem[ms.drawAt+1] = byte(ms.under), byte(ms.under>>8)
	}
}
