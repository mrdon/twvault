//go:build darwin || (linux && twposixlocks)

package dos

// macOS has no OFD locks, so it uses POSIX locks (see posixLocker). Linux
// uses them too when built with the twposixlocks tag, to test them.
func newPlatformLocker() fileLocker { return newPosixLocker() }

// LocksSpanProcesses reports whether file sharing and record locks are
// seen by other processes using the same files, so separate twvault
// processes can safely play one multi-node game together.
const LocksSpanProcesses = true

// lockViolation is always false: POSIX locks are advisory, so reads and
// writes are never refused.
func lockViolation(error) bool { return false }
