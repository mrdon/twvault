//go:build !linux && !windows && !darwin

package dos

func newPlatformLocker() fileLocker { return newMemLocker() }

// LocksSpanProcesses reports whether file sharing and record locks are
// seen by other processes using the same files. Here they are not: the
// locks only coordinate machines within one process.
const LocksSpanProcesses = false

// lockViolation is always false: these locks are advisory, so reads and
// writes are never refused.
func lockViolation(error) bool { return false }
