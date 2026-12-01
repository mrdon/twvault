//go:build unix

package dos

import (
	"errors"
	"io"
	"os"
	"sort"
	"sync"

	"golang.org/x/sys/unix"
)

// posixLocker implements fileLocker with POSIX fcntl record locks, for
// platforms without OFD locks (macOS). POSIX locks belong to the process,
// not the open file, which breaks DOS semantics twice over, so it works
// in two layers:
//
//   - Handles in one process never conflict through fcntl, so a memLocker
//     decides conflicts within the process, and fcntl only carries the
//     process's combined locks to other processes.
//   - Closing any descriptor of a file drops all the process's locks on
//     it, so Close keeps a file open (parked) while other handles still
//     hold locks on the same file, and closes it once they are gone.
//
// Each twvault process is one player, so this gives each player's locks
// to the others.
type posixLocker struct {
	mu     sync.Mutex
	mem    *memLocker
	parked map[string][]*os.File
}

func newPosixLocker() *posixLocker {
	return &posixLocker{mem: newMemLocker(), parked: map[string][]*os.File{}}
}

func posixFcntl(f *os.File, cmd int, lk *unix.Flock_t) error {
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

func posixRange(typ int16, off, n int64) *unix.Flock_t {
	return &unix.Flock_t{Type: typ, Whence: io.SeekStart, Start: off, Len: n}
}

func (l *posixLocker) Lock(f *os.File, off, n int64, excl bool) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := l.mem.Lock(f, off, n, excl); err != nil {
		return err
	}
	// No other handle here holds a conflicting lock, so this can only
	// add to the process's lock on the range, never weaken it.
	typ := int16(unix.F_RDLCK)
	if excl {
		typ = unix.F_WRLCK
	}
	err := posixFcntl(f, unix.F_SETLK, posixRange(typ, off, n))
	if excl && errors.Is(err, unix.EBADF) {
		// A write lock needs a writable descriptor; fall back to a read
		// lock on read-only files (it still excludes other writers).
		err = posixFcntl(f, unix.F_SETLK, posixRange(unix.F_RDLCK, off, n))
	}
	if err != nil {
		l.mem.Unlock(f, off, n)
		if errors.Is(err, unix.EAGAIN) || errors.Is(err, unix.EACCES) {
			return errLockConflict
		}
		return err
	}
	return nil
}

func (l *posixLocker) Unlock(f *os.File, off, n int64) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.mem.Unlock(f, off, n)
	key := lockKey(f)
	err := l.unlockUncovered(f, key, off, n)
	l.closeParked(key)
	return err
}

// unlockUncovered drops the process's lock on the parts of [off, off+n)
// that no handle in the process still locks. Handles' locks that overlap
// are all shared (anything else would have conflicted), so the parts
// still covered keep the read lock they already have.
func (l *posixLocker) unlockUncovered(f *os.File, key string, off, n int64) error {
	var held []memLock
	for _, lk := range l.mem.locks[key] {
		if lk.off < off+n && off < lk.off+lk.n {
			held = append(held, lk)
		}
	}
	sort.Slice(held, func(i, j int) bool { return held[i].off < held[j].off })
	var firstErr error
	unlock := func(from, to int64) {
		if from >= to {
			return
		}
		if err := posixFcntl(f, unix.F_SETLK, posixRange(unix.F_UNLCK, from, to-from)); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	pos, end := off, off+n
	for _, lk := range held {
		unlock(pos, min(lk.off, end))
		pos = max(pos, lk.off+lk.n)
	}
	unlock(pos, end)
	return firstErr
}

// Conflicts checks this process's other handles, then other processes:
// F_GETLK never reports the asking process's own locks.
func (l *posixLocker) Conflicts(f *os.File, off, n int64) (bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if busy, _ := l.mem.Conflicts(f, off, n); busy {
		return true, nil
	}
	lk := posixRange(unix.F_WRLCK, off, n)
	if err := posixFcntl(f, unix.F_GETLK, lk); err != nil {
		return false, err
	}
	return lk.Type != unix.F_UNLCK, nil
}

func (l *posixLocker) Release(f *os.File) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.release(f)
	l.closeParked(lockKey(f))
}

func (l *posixLocker) release(f *os.File) {
	key := lockKey(f)
	var mine []memLock
	for _, lk := range l.mem.locks[key] {
		if lk.owner == f {
			mine = append(mine, lk)
		}
	}
	l.mem.Release(f)
	for _, lk := range mine {
		l.unlockUncovered(f, key, lk.off, lk.n)
	}
}

func (l *posixLocker) Close(f *os.File) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.release(f)
	key := lockKey(f)
	if len(l.mem.locks[key]) > 0 {
		// Closing now would drop the other handles' locks.
		l.parked[key] = append(l.parked[key], f)
		return nil
	}
	err := f.Close()
	l.closeParked(key)
	return err
}

// closeParked closes the files parked for key once no handle in the
// process holds a lock on it.
func (l *posixLocker) closeParked(key string) {
	if len(l.mem.locks[key]) > 0 {
		return
	}
	for _, f := range l.parked[key] {
		f.Close()
	}
	delete(l.parked, key)
}
