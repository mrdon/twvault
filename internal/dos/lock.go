package dos

import (
	"errors"
	"os"
)

// errLockConflict reports that a byte range is locked by another open file.
var errLockConflict = errors.New("lock conflict")

// fileLocker places non-blocking byte-range locks on host files. Locks are
// owned by the open file (not the process), so two handles opened
// separately conflict even within one process, while dup'd DOS handles,
// which share one *os.File, do not.
//
// On Linux this is backed by open-file-description (OFD) locks, which also
// work between processes sharing a data directory. Other platforms use an
// in-process lock manager (see lock_other.go).
type fileLocker interface {
	// Lock locks [off, off+n). excl selects an exclusive lock; shared locks
	// only conflict with exclusive ones. Returns errLockConflict on conflict.
	Lock(f *os.File, off, n int64, excl bool) error
	// Unlock releases [off, off+n).
	Unlock(f *os.File, off, n int64) error
	// Conflicts reports whether an exclusive lock on [off, off+n) by f
	// would conflict with a lock held through another open file.
	Conflicts(f *os.File, off, n int64) (bool, error)
	// Release drops every lock held by f.
	Release(f *os.File)
	// Close releases f's locks and closes it. Host files that may hold
	// locks are closed only through here: where locks belong to the
	// process (posixLocker), closing any descriptor of a file drops them
	// all, so the close may have to wait.
	Close(f *os.File) error
}

// locker is the platform's fileLocker.
var locker fileLocker = newPlatformLocker()
