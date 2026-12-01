//go:build windows

package game

import (
	"errors"
	"os"

	"golang.org/x/sys/windows"
)

// errHeld reports that someone else holds a lock tryLock asked for.
var errHeld = errors.New("lock held")

// Windows locks are mandatory byte ranges, so the lock goes on one byte
// far past the end of the file, where it doesn't stop others reading the
// holder's name written at the start.
const lockOffset = 1 << 40

func lockByte(f *os.File, flags uint32) error {
	ov := &windows.Overlapped{Offset: lockOffset & 0xFFFFFFFF, OffsetHigh: lockOffset >> 32}
	return windows.LockFileEx(windows.Handle(f.Fd()), flags, 0, 1, 0, ov)
}

func unlockByte(f *os.File) error {
	ov := &windows.Overlapped{Offset: lockOffset & 0xFFFFFFFF, OffsetHigh: lockOffset >> 32}
	return windows.UnlockFileEx(windows.Handle(f.Fd()), 0, 1, 0, ov)
}

// tryLock takes a lock on f without waiting: exclusive, or shared with
// other shared holders.
func tryLock(f *os.File, excl bool) error {
	flags := uint32(windows.LOCKFILE_FAIL_IMMEDIATELY)
	if excl {
		flags |= windows.LOCKFILE_EXCLUSIVE_LOCK
	}
	err := lockByte(f, flags)
	if errors.Is(err, windows.ERROR_LOCK_VIOLATION) {
		return errHeld
	}
	return err
}

// share turns f's exclusive lock into a shared one with no gap between:
// a handle may hold a shared lock over its own exclusive one, and the
// first unlock of the range then drops the exclusive lock.
func share(f *os.File) error {
	if err := lockByte(f, 0); err != nil {
		return err
	}
	return unlockByte(f)
}

func unlock(f *os.File) { unlockByte(f) }
