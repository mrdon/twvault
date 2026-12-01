//go:build unix

package game

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

// errHeld reports that someone else holds a lock tryLock asked for.
var errHeld = errors.New("lock held")

// tryLock takes a whole-file lock on f without waiting: exclusive, or
// shared with other shared holders.
func tryLock(f *os.File, excl bool) error {
	how := unix.LOCK_SH
	if excl {
		how = unix.LOCK_EX
	}
	err := unix.Flock(int(f.Fd()), how|unix.LOCK_NB)
	if errors.Is(err, unix.EWOULDBLOCK) {
		return errHeld
	}
	return err
}

// share turns f's exclusive lock into a shared one.
func share(f *os.File) error { return unix.Flock(int(f.Fd()), unix.LOCK_SH) }

func unlock(f *os.File) { unix.Flock(int(f.Fd()), unix.LOCK_UN) }
