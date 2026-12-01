//go:build linux && !twposixlocks

package dos

import (
	"errors"
	"io"
	"os"

	"golang.org/x/sys/unix"
)

// ofdLocker implements fileLocker with Linux open-file-description locks.
type ofdLocker struct{}

func newPlatformLocker() fileLocker { return ofdLocker{} }

func (ofdLocker) fcntl(f *os.File, cmd int, lk *unix.Flock_t) error {
	rc, err := f.SyscallConn()
	if err != nil {
		return err
	}
	var opErr error
	if err := rc.Control(func(fd uintptr) {
		opErr = unix.FcntlFlock(fd, cmd, lk)
	}); err != nil {
		return err
	}
	return opErr
}

func flock(typ int16, off, n int64) *unix.Flock_t {
	return &unix.Flock_t{Type: typ, Whence: io.SeekStart, Start: off, Len: n}
}

func (l ofdLocker) Lock(f *os.File, off, n int64, excl bool) error {
	typ := int16(unix.F_RDLCK)
	if excl {
		typ = unix.F_WRLCK
	}
	err := l.fcntl(f, unix.F_OFD_SETLK, flock(typ, off, n))
	if excl && errors.Is(err, unix.EBADF) {
		// A write lock needs a writable descriptor; fall back to a read
		// lock on read-only files (it still excludes other writers).
		err = l.fcntl(f, unix.F_OFD_SETLK, flock(unix.F_RDLCK, off, n))
	}
	if errors.Is(err, unix.EAGAIN) || errors.Is(err, unix.EACCES) {
		return errLockConflict
	}
	return err
}

func (l ofdLocker) Unlock(f *os.File, off, n int64) error {
	return l.fcntl(f, unix.F_OFD_SETLK, flock(unix.F_UNLCK, off, n))
}

func (l ofdLocker) Conflicts(f *os.File, off, n int64) (bool, error) {
	lk := flock(unix.F_WRLCK, off, n)
	if err := l.fcntl(f, unix.F_OFD_GETLK, lk); err != nil {
		return false, err
	}
	return lk.Type != unix.F_UNLCK, nil
}

// Release is a no-op: closing the descriptor drops its OFD locks.
func (ofdLocker) Release(*os.File) {}

func (ofdLocker) Close(f *os.File) error { return f.Close() }

// LocksSpanProcesses reports whether file sharing and record locks are
// seen by other processes using the same files, so separate twvault
// processes can safely play one multi-node game together.
const LocksSpanProcesses = true

// lockViolation is always false: OFD locks are advisory, so reads and
// writes are never refused.
func lockViolation(error) bool { return false }
