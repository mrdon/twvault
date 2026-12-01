package dos

import (
	"os"
	"path/filepath"
	"sync"
)

// memLocker is an in-process lock manager. It enforces locks between
// goroutines/Machines in one process only: alone it is the locker where
// the platform has nothing better, and posixLocker builds on it.
type memLocker struct {
	mu    sync.Mutex
	locks map[string][]memLock
}

type memLock struct {
	owner  *os.File
	off, n int64
	excl   bool
}

func newMemLocker() *memLocker { return &memLocker{locks: map[string][]memLock{}} }

func lockKey(f *os.File) string {
	p, err := filepath.Abs(f.Name())
	if err != nil {
		return f.Name()
	}
	return p
}

func (l *memLocker) conflict(key string, f *os.File, off, n int64, excl bool) bool {
	for _, lk := range l.locks[key] {
		if lk.owner != f && (excl || lk.excl) && off < lk.off+lk.n && lk.off < off+n {
			return true
		}
	}
	return false
}

func (l *memLocker) Lock(f *os.File, off, n int64, excl bool) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	key := lockKey(f)
	if l.conflict(key, f, off, n, excl) {
		return errLockConflict
	}
	l.locks[key] = append(l.locks[key], memLock{owner: f, off: off, n: n, excl: excl})
	return nil
}

func (l *memLocker) Unlock(f *os.File, off, n int64) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	key := lockKey(f)
	list := l.locks[key][:0]
	for _, lk := range l.locks[key] {
		if lk.owner != f || lk.off != off || lk.n != n {
			list = append(list, lk)
		}
	}
	l.locks[key] = list
	return nil
}

func (l *memLocker) Conflicts(f *os.File, off, n int64) (bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.conflict(lockKey(f), f, off, n, true), nil
}

func (l *memLocker) Release(f *os.File) {
	l.mu.Lock()
	defer l.mu.Unlock()
	key := lockKey(f)
	list := l.locks[key][:0]
	for _, lk := range l.locks[key] {
		if lk.owner != f {
			list = append(list, lk)
		}
	}
	if len(list) == 0 {
		delete(l.locks, key)
	} else {
		l.locks[key] = list
	}
}

func (l *memLocker) Close(f *os.File) error {
	l.Release(f)
	return f.Close()
}
