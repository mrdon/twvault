package dos

import (
	"errors"
	"io"

	"github.com/mrdon/twvault/internal/term"
)

// The local screen is for sysop programs (editors, maintenance) that were
// run at the BBS machine itself: they draw on the PC's text screen with
// direct video writes and the BIOS, and read the PC keyboard. Attaching
// it shows that screen, as it looked, on a modern terminal: every cell is
// sent as UTF-8 with its exact VGA colours, so it must not go through
// another CP437 translation (term.Filter).

// ErrStopped is returned by Run after Stop.
var ErrStopped = errors.New("program stopped")

// ErrTooLong is how Run ends a program past MaxInstructions.
var ErrTooLong = errors.New("program ran too long")

// AttachLocalScreen makes the user the local sysop: the 80x25 text screen
// is rendered to out (diffed, about every 40ms and whenever the program
// waits for a key, and once more when it exits) and the console input is
// the PC keyboard. Queue keys on the input with Input.WriteKeys (see
// KeyDecoder) so programs see real scan codes. Do not combine with
// AttachSerial.
func (m *Machine) AttachLocalScreen(out io.Writer) {
	m.local.Out = out
	m.EnableScreenScrape()
	m.scrape.direct = true
}

// Stop asks the running program to stop; Run returns ErrStopped. Open
// files are closed, but whatever the program had not written is lost.
// Safe to call from any goroutine.
func (m *Machine) Stop() { m.stopReq.Store(true) }

// Repaint asks for the whole screen to be sent again at the next flush,
// e.g. after something else drew over the terminal. Safe to call from any
// goroutine.
func (m *Machine) Repaint() { m.repaintReq.Store(true) }

// LocalScreenReset is what to send the terminal after a local-screen
// program, to undo the scroll region, colours, hidden cursor and mouse
// reporting.
const LocalScreenReset = "\x1b[r\x1b[0m\x1b[?25h" + mouseReportOff

// cellSGR selects DOS attribute a in 24-bit colour. Bit 7 is blink, or
// background intensity when the program turned blinking off.
func cellSGR(a byte, brightBG bool) string {
	bg := int(a>>4) & 7
	blink := a&0x80 != 0
	if brightBG && blink {
		bg, blink = bg+8, false
	}
	return term.CellSGR(int(a&0x0F), bg, blink)
}

// AttachTerminal makes the machine a caller's PC running a terminal
// program: COM port com (1 or 2) is the modem line (Console: what the BBS sends arrives on
// Console.In, what the program transmits goes to Console.Out), and the
// user sits at the PC, seeing its text screen on out and typing on kbd
// (queue keys with Input.WriteKeys). connect, if set, is called (on the
// machine's goroutine) the first time the program raises DTR: when a
// terminal program takes the line, which is when the call connects.
func (m *Machine) AttachTerminal(out io.Writer, kbd *Input, com int, connect func()) {
	m.attachSerialPort(com)
	m.uart.modem = true
	m.uart.onDTR = connect
	m.AttachLocalScreen(out)
	m.local.In = kbd
}
