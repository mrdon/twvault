package dos

import "github.com/mrdon/twvault/internal/log"

// checkHangup ends the program when HangupExit is set and the caller has
// disconnected (console input closed and drained). Doors that do their
// I/O through DOS have no carrier-detect line to watch; under a BBS the
// session ended with the call, and here it ends the same way instead of
// leaving the program polling an empty keyboard forever.
func (m *Machine) checkHangup() {
	in := m.Console.In
	if !m.HangupExit || m.exited || in == nil || !in.closedSeen() {
		return
	}
	if _, pending := in.peek(); pending {
		return
	}
	log.Info("caller hung up; ending program")
	m.exit(0)
}
