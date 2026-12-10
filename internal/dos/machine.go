// Package dos runs real-mode DOS programs on the cpu interpreter, with DOS
// and BIOS services implemented in Go and files mapped to a host directory.
package dos

import (
	"errors"
	"fmt"
	"io"
	"sync/atomic"
	"time"

	"github.com/mrdon/twvault/internal/cpu"
	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/internal/log"
)

// Memory layout (paragraph segments).
const (
	stubSeg     = 0xF000 // host interrupt stubs
	dosDataSeg  = 0x0050 // small DOS data area (DTA default, etc.)
	firstMCBSeg = 0x0100
	memTopSeg   = 0xA000 // end of conventional memory
)

// ErrExit is returned by Run when the program terminates normally.
type ErrExit struct{ Code byte }

func (e *ErrExit) Error() string { return fmt.Sprintf("program exited with code %d", e.Code) }

// Console is the program's terminal: bytes the program writes go to Out,
// keystrokes come from In.
type Console struct {
	Out io.Writer
	In  *Input
}

// Machine is one DOS process running on its own CPU.
type Machine struct {
	CPU     *cpu.CPU
	Console Console
	FS      *FS

	psp      uint16
	dta      [2]uint16 // seg, off
	exitCode byte
	exited   bool
	files    *handleTable
	find     map[uint32]*findState // keyed by DTA linear address
	start    time.Time
	lastTick time.Time
	idle     idleTracker
	verifyOn bool
	breakOn  bool
	retrace  byte
	con      conState
	// local is the sysop's screen/keyboard seen by DOS and BIOS console
	// services. It is the user's console unless a serial port is attached.
	local Console
	uart  *uart
	com   comState // INT 14h serial/FOSSIL state
	pic   pic
	// scrape, when set, sends the user the text screen (screenscrape.go).
	scrape *screenScraper
	mouse  mouseState // INT 33h, see mouse.go
	pit    pit
	watch  watchState
	// Requests from other goroutines (see Stop and Repaint).
	stopReq    atomic.Bool
	suspendReq atomic.Bool // see Suspend
	yieldedAt  time.Time   // see yieldTick
	goschedAt  time.Time   // see yieldTick (js)
	repaintReq atomic.Bool
	// MaxInstructions, if set, ends a program that runs more instructions
	// than this with ErrTooLong: for programs no one is at the keyboard of
	// (maintenance, mods), so one stuck in a loop can't run forever. By
	// instruction count, not time, so a replay ends at the same point.
	MaxInstructions uint64
	// TraceInts logs every interrupt call when debug logging is enabled.
	TraceInts bool
	// Share enforces file sharing modes and record locks (INT 21h AH=5Ch)
	// as SHARE.EXE did, for multinode games. Off, sharing modes are
	// ignored and lock calls succeed without locking, as on DOS without
	// SHARE where single-node doors ran.
	Share bool
	// NoMouse hides the mouse driver from a local-screen program, for
	// unattended runs whose scripted answers expect the screens a PC
	// without a mouse showed.
	NoMouse bool
	// StaleRAM, if non-zero, is the byte an EXE's uninitialized data area
	// (see loadEXE) starts filled with, instead of the zeros of the
	// emulator's fresh memory.
	StaleRAM byte
	// InputTimeout, if set, ends an unattended program that waits in a
	// blocking keyboard read this long with no input; Run then returns
	// ErrInputTimeout.
	InputTimeout  time.Duration
	inputTimedOut bool
	// HangupExit ends the program once Console.In is closed and drained
	// (see checkHangup); for doors whose remote link is DOS console I/O.
	HangupExit bool
	// MaxBusy, if between 0 and 1, holds the program to that share of
	// one core (see throttle.go).
	MaxBusy float64
	thr     throttleState
	// Events, if set, gets the program's file I/O and is told when the
	// program waits for input (see package events).
	Events *events.Log

	// The program's clock (Now), in loc: the host's time plus clockOff,
	// read at timer ticks, or a replayed journal's (journal.go).
	clock    time.Time
	loc      *time.Location
	clockOff time.Duration
	jr       *journal
	// ReplaySpeed paces a replay: 1 runs it at the recorded speed, 2
	// twice as fast; 0 (the default) as fast as possible.
	ReplaySpeed float64
	// ReplayDone, if set, is called (on the machine's goroutine) when a
	// replay reaches the end of its journal or EndReplay. It may call
	// GoLive to play on from there; otherwise Run returns ErrReplayEnd.
	ReplayDone func()
}

// New creates a machine whose C: drive is the host directory root.
func New(root string, con Console) *Machine {
	m := &Machine{Console: con, local: con, FS: NewFS(root), find: map[uint32]*findState{},
		start: time.Now(), clock: time.Now(), loc: time.Local}
	m.CPU = cpu.New(m)
	m.files = newHandleTable()
	m.initBIOS()
	m.initVideo()
	m.initMemory()
	// A booted PC's BIOS leaves unused IRQs (3, 4, 5, 7) masked; Protect!
	// EXE (used by TW2002 v2 betas 5-8) checks the mask isn't all clear.
	m.pic.imr = 0xB8
	// Tell the event log the moment the program is seen waiting for
	// input, not at the next timer tick: it cuts the turn and types the
	// next queued command then. A program driven through the input
	// channel otherwise sits idle for up to a tick at every prompt. The
	// moment is counted in polls, so a replay sees it at the same point.
	m.idle.onWait = func() { m.Events.Waiting() }
	return m
}

// Enable386 makes the CPU an 80386 (real mode) with an 80387
// coprocessor, as TradeWars 2002 v3 requires.
func (m *Machine) Enable386() {
	m.CPU.Enable386(true)
}

// Run executes until the program exits or a fault occurs.
func (m *Machine) Run() error {
	machineStarted()
	defer machineDone()
	return m.journalEnd(m.run())
}

func (m *Machine) run() error {
	c := m.CPU
	defer m.files.closeAll()
	for !m.exited {
		if m.stopReq.Load() || m.suspendDue() {
			m.scrapeFlush()
			return ErrStopped
		}
		if m.MaxInstructions > 0 && c.Cycles >= m.MaxInstructions {
			m.scrapeFlush()
			return ErrTooLong
		}
		n, ok := m.batchLen()
		if !ok {
			if err := m.replayOver(); err != nil {
				return err
			}
			continue
		}
		for i := 0; i < n && !m.exited; {
			// The checks below happen as if after every instruction:
			// Run returns after any instruction that could change what
			// they look at (one that calls into the machine, or HLT),
			// and k ends the run at each UART check.
			k := n - i
			if m.uart != nil {
				k = min(k, 64-int(c.Cycles&63))
			}
			ran, err := c.Run(k)
			i += ran
			if err != nil {
				return m.faultErr(err)
			}
			// By instruction count, not position in the batch: batches
			// end early when the host sleeps, which a replay doesn't.
			if c.Cycles&63 == 0 && m.uart != nil {
				m.checkIRQ()
			}
			if c.Halted {
				c.Halted = false
				m.idle.wait(m.Console.In, 10*time.Millisecond)
			}
			// After a sleep, see to the clock straight away.
			if m.idle.slept {
				m.idle.slept = false
				break
			}
		}
		// Whatever the program can notice happens only at a timer tick,
		// which a journal notes, so a replay does it at the same point.
		if m.timerTick() {
			m.scrapeTick()
			m.checkWatches()
			m.checkHangup()
			if m.idle.waiting {
				m.Events.Waiting()
			}
		}
		m.throttle()
		m.yieldTick()
	}
	m.scrapeDone() // the program's last screen
	if m.inputTimedOut {
		return ErrInputTimeout
	}
	return &ErrExit{Code: m.exitCode}
}

func (m *Machine) faultErr(err error) error {
	var f *cpu.Fault
	if errors.As(err, &f) {
		log.Error("cpu fault", "cs", fmt.Sprintf("%04X", f.CS), "ip", fmt.Sprintf("%04X", f.IP), "msg", f.Msg,
			"bytes", fmt.Sprintf("% X", m.CPU.Mem[cpu.Linear(f.CS, f.IP):cpu.Linear(f.CS, f.IP)+8]))
	}
	return err
}

// retry re-executes the current interrupt stub after waiting briefly for
// input. Blocking services use it so the run loop keeps ticking while the
// program waits for a keystroke.
func (m *Machine) retry() {
	m.CPU.IP -= 2
	if m.checkHangup(); m.exited {
		return
	}
	if m.idle.blocked(m.Console.In) || m.waitedTooLong() {
		return
	}
	m.idle.wait(m.Console.In, 20*time.Millisecond)
}

func (m *Machine) exit(code byte) {
	m.exitCode = code
	m.exited = true
}

// Trap dispatches a host interrupt stub.
func (m *Machine) Trap(c *cpu.CPU, n byte) {
	if m.TraceInts && log.Enabled() {
		log.Debug("int", "n", fmt.Sprintf("%02X", n), "ax", fmt.Sprintf("%04X", c.R[cpu.AX]),
			"bx", fmt.Sprintf("%04X", c.R[cpu.BX]), "cx", fmt.Sprintf("%04X", c.R[cpu.CX]),
			"dx", fmt.Sprintf("%04X", c.R[cpu.DX]))
	}
	if !idleService(n, c.AH(), c.AL()) {
		m.idle.active()
	}
	if n != 0x08 && n != 0x1C {
		// These stubs return with RETF 2, keeping our flags, but entering
		// the interrupt cleared IF. Real DOS/BIOS handlers re-enable
		// interrupts, so restore the caller's IF from the stacked flags.
		stacked := c.Read16(c.S[cpu.SS], c.R[cpu.SP]+4)
		c.Flags = c.Flags&^cpu.FlagIF | stacked&cpu.FlagIF
	}
	switch n {
	case 0x08:
		m.int08()
	case 0x10:
		m.int10()
	case 0x11:
		c.R[cpu.AX] = 0x0021 // 80x25 colour, 1 floppy bit clear
		if c.FPU != nil {
			c.R[cpu.AX] |= 0x0002 // math coprocessor installed
		}
	case 0x12:
		c.R[cpu.AX] = 640
	case 0x14:
		m.int14()
	case 0x15:
		c.SetAH(0x86)
		c.SetCF(true)
	case 0x16:
		m.int16()
	case 0x1A:
		m.int1A()
	case 0x20:
		m.exit(0)
	case 0x21:
		m.int21()
	case 0x28: // DOS idle
		m.idle.poll(m.Console.In)
	case 0x2F:
		m.int2F()
	case 0x33:
		m.int33()
	case 0x67:
		c.SetAH(0x84) // EMS function not supported
	default:
		// Unhandled vectors (e.g. 1B, 1C, 23, 24) are no-ops.
		if n < 0x08 || (n > 0x1F && n != 0x23 && n != 0x24 && n != 0x1C && n != 0x1B) {
			log.Debug("unhandled interrupt", "n", fmt.Sprintf("%02X", n), "ax", fmt.Sprintf("%04X", c.R[cpu.AX]))
		}
	}
}

// int2F is the multiplex interrupt: nothing is installed (AL=0 for
// install checks) except SHARE (AX=1000h), whose file sharing and locking
// this DOS provides (enforced only with Share; TW2002 v3 checks for it).
// Windows calls (AH=16h) are left unanswered except the idle call.
func (m *Machine) int2F() {
	c := m.CPU
	switch {
	case c.R[cpu.AX] == 0x1000:
		c.SetAL(0xFF)
	case c.R[cpu.AX] == 0x1680: // release time slice: an idle call
		m.idle.poll(m.Console.In)
	case c.AH() != 0x16:
		c.SetAL(0)
	}
}

// idleService reports whether a call is the kind a program makes while
// waiting for input (keyboard polls, clock reads, idle calls).
func idleService(n, ah, al byte) bool {
	switch n {
	case 0x08, 0x14, 0x16, 0x1A, 0x1C, 0x28:
		return true // int14 marks its own real work active
	case 0x2F:
		return ah == 0x16 && al == 0x80
	case 0x33: // mouse position and button polls
		return ah == 0 && (al == 0x03 || al == 0x05 || al == 0x06)
	case 0x21:
		switch ah {
		case 0x06, 0x0B, 0x2A, 0x2C:
			return true
		case 0x44:
			return al == 0x06
		}
	}
	return false
}

// In handles port reads. Only the bits programs commonly poll are modelled.
func (m *Machine) In(port uint16, word bool) uint16 {
	if m.TraceInts && port != 0x3DA && log.Enabled() {
		log.Debug("in", "port", fmt.Sprintf("%04X", port))
	}
	if m.uart != nil && m.uart.owns(port) {
		return uint16(m.uartIn(port))
	}
	if v, ok := m.pitIn(port); ok {
		return v
	}
	switch port {
	case 0x21:
		return uint16(m.pic.imr)
	case 0x3DA: // CGA status: toggle retrace bits so wait loops terminate
		m.retrace ^= 0x09
		return uint16(m.retrace)
	case 0x60:
		return 0
	case 0x61:
		return 0x20
	}
	return 0xFFFF
}

// Out handles port writes; most (speaker, CRTC cursor updates...) are ignored.
func (m *Machine) Out(port uint16, val uint16, word bool) {
	if m.TraceInts && log.Enabled() && port != 0x3D4 && port != 0x3D5 {
		log.Debug("out", "port", fmt.Sprintf("%04X", port), "val", fmt.Sprintf("%04X", val))
	}
	if m.uart != nil && m.uart.owns(port) {
		m.uartOut(port, byte(val))
		return
	}
	if m.pitOut(port, byte(val)) {
		return
	}
	m.picOut(port, byte(val))
}
