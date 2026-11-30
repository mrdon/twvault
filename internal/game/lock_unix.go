//go:build unix

package game

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

const lockFile = ".tw-lock"

// lockGame takes the exclusive per-game lock that keeps single-node
// versions to one player at a time. The lock file records who holds it:
// a name, optionally followed by a tab and what they are doing, which
// completes the "<name> is ..." message others get.
func lockGame(dir, who string) (release func(), err error) {
	p := filepath.Join(dir, lockFile)
	f, err := os.OpenFile(p, os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		return nil, err
	}
	if err := unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		holder, _ := os.ReadFile(p)
		f.Close()
		if errors.Is(err, unix.EWOULDBLOCK) {
			name, doing, ok := strings.Cut(strings.TrimSpace(string(holder)), "\t")
			if name == "" {
				name = "another player"
			}
			if !ok {
				doing = "is playing this game right now; this version allows one player at a time"
			}
			return nil, fmt.Errorf("%s %s", name, doing)
		}
		return nil, err
	}
	f.Truncate(0)
	f.WriteAt([]byte(who+"\n"), 0)
	return func() {
		f.Truncate(0)
		unix.Flock(int(f.Fd()), unix.LOCK_UN)
		f.Close()
	}, nil
}
