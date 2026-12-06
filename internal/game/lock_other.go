//go:build !unix && !windows

package game

// lockGame is a no-op where flock isn't available.
func lockGame(dir, who string) (release func(), err error) { return func() {}, nil }

// Locked can't tell here: it reports the lock held, so checks pass.
func Locked(dir string) bool { return true }

// nodeLock is unused here: without cross-process locks (see
// dos.LocksSpanProcesses) multi-node games run one player at a time.
type nodeLock struct{ alone bool }

func lockNode(dir, who string, node int) (*nodeLock, int, error) {
	return &nodeLock{alone: true}, max(node, 1), nil
}

func (l *nodeLock) share() error { return nil }
func (l *nodeLock) release()     {}
