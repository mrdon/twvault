//go:build windows

package dos

import (
	"errors"
	"os"
	"sync"
	"time"

	"golang.org/x/sys/windows"
)

// winLocker implements fileLocker with LockFileEx, the descendant of DOS
// SHARE's record locks: they belong to the file handle and are seen by
// every process. Like SHARE's they are mandatory, so another handle's
// read or write of a locked range fails (see lockViolation).
//
// Windows drops a handle's locks when it closes, but only eventually, so
// the locks each file holds are kept here and Release removes them first.
type winLocker struct {
	mu    sync.Mutex
	locks map[*os.File][]lockRange
}

func newPlatformLocker() fileLocker { return &winLocker{locks: map[*os.File][]lockRange{}} }

func winLock(f *os.File, off, n int64, flags uint32) error {
	return control(f, func(h windows.Handle) error {
		ov := overlapped(off)
		return windows.LockFileEx(h, flags|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, uint32(n), uint32(n>>32), ov)
	})
}

func winUnlock(f *os.File, off, n int64) error {
	return control(f, func(h windows.Handle) error {
		return windows.UnlockFileEx(h, 0, uint32(n), uint32(n>>32), overlapped(off))
	})
}

func overlapped(off int64) *windows.Overlapped {
	return &windows.Overlapped{Offset: uint32(off), OffsetHigh: uint32(off >> 32)}
}

func control(f *os.File, op func(windows.Handle) error) error {
	rc, err := f.SyscallConn()
	if err != nil {
		return err
	}
	var opErr error
	if err := rc.Control(func(fd uintptr) { opErr = op(windows.Handle(fd)) }); err != nil {
		return err
	}
	return opErr
}

func (l *winLocker) Lock(f *os.File, off, n int64, excl bool) error {
	var flags uint32
	if excl {
		flags = windows.LOCKFILE_EXCLUSIVE_LOCK
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := winLock(f, off, n, flags); err != nil {
		if lockViolation(err) {
			return errLockConflict
		}
		return err
	}
	l.locks[f] = append(l.locks[f], lockRange{off, n})
	return nil
}

func (l *winLocker) Unlock(f *os.File, off, n int64) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	list := l.locks[f]
	for i, r := range list {
		if r.off == off && r.n == n {
			l.locks[f] = append(list[:i], list[i+1:]...)
			return winUnlock(f, off, n)
		}
	}
	return nil
}

// Conflicts probes with an exclusive lock, as Windows can't report the
// locks on a range. f must not hold a lock overlapping the range itself:
// the probe would find its own lock (acquireShare probes before f takes
// any).
//
// Another process probing the same range at the same moment holds it
// exclusively for an instant, and would read as a conflict: two nodes
// opening one file together would both be refused. A probe lock is gone
// in microseconds while a real holder keeps its lock, so a conflict
// counts only once it outlasts a few retries.
func (l *winLocker) Conflicts(f *os.File, off, n int64) (bool, error) {
	for try := 0; ; try++ {
		err := winLock(f, off, n, windows.LOCKFILE_EXCLUSIVE_LOCK)
		if err == nil {
			return false, winUnlock(f, off, n)
		}
		if !lockViolation(err) {
			return false, err
		}
		if try == probeRetries {
			return true, nil
		}
		time.Sleep(time.Millisecond)
	}
}

// probeRetries bounds how long Conflicts waits out another process's
// probe before calling the range held.
const probeRetries = 20

func (l *winLocker) Release(f *os.File) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, r := range l.locks[f] {
		winUnlock(f, r.off, r.n)
	}
	delete(l.locks, f)
}

func (l *winLocker) Close(f *os.File) error {
	l.Release(f)
	return f.Close()
}

// lockViolation reports whether err is a read, write or lock refused
// because another handle has the range locked.
func lockViolation(err error) bool {
	return errors.Is(err, windows.ERROR_LOCK_VIOLATION)
}

// LocksSpanProcesses reports whether file sharing and record locks are
// seen by other processes using the same files, so separate twvault
// processes can safely play one multi-node game together.
const LocksSpanProcesses = true
