//go:build unix

package game

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"golang.org/x/sys/unix"
)

const lockFile = ".tw-lock"

// lockGame takes the exclusive per-game lock that keeps single-node
// versions to one player at a time and sysop tools away from players.
// The lock file records who holds it: a name, optionally followed by a
// tab and what they are doing, which completes the "<name> is ..."
// message others get.
func lockGame(dir, who string) (release func(), err error) {
	f, err := openLock(dir)
	if err != nil {
		return nil, err
	}
	if err := unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		f.Close()
		return nil, lockHeld(dir, err)
	}
	setHolder(f, who)
	return func() {
		f.Truncate(0)
		unix.Flock(int(f.Fd()), unix.LOCK_UN)
		f.Close()
	}, nil
}

// nodeLock is a multi-node player's hold on a game: the game lock, shared
// with the other players (so a sysop tool, which takes it exclusively,
// waits for everyone to leave), and an exclusive lock on its node.
//
// A player who finds nobody else on gets the game lock exclusively
// instead, so it can run setup and maintenance alone; share then lets
// the others in.
type nodeLock struct {
	game, node *os.File
	alone      bool
}

// maxNodes caps how many players one multi-node game takes at once.
const maxNodes = 32

const nodeLockPrefix = ".tw-node-"

// lockNode joins a multi-node game as who, on node if it is above zero
// and otherwise on the lowest free node. It returns the node taken.
func lockNode(dir, who string, node int) (*nodeLock, int, error) {
	f, err := openLock(dir)
	if err != nil {
		return nil, 0, err
	}
	l := &nodeLock{game: f}
	fd := int(f.Fd())
	if unix.Flock(fd, unix.LOCK_EX|unix.LOCK_NB) == nil {
		l.alone = true
		setHolder(f, who+"\tis getting this game ready to play; try again in a minute")
	} else if err := unix.Flock(fd, unix.LOCK_SH|unix.LOCK_NB); err != nil {
		f.Close()
		return nil, 0, lockHeld(dir, err)
	}
	first, last := 1, maxNodes
	if node > 0 {
		first, last = node, node
	}
	for n := first; n <= last; n++ {
		nf, err := os.OpenFile(filepath.Join(dir, fmt.Sprint(nodeLockPrefix, n)), os.O_RDWR|os.O_CREATE, 0o644)
		if err != nil {
			l.release()
			return nil, 0, err
		}
		if unix.Flock(int(nf.Fd()), unix.LOCK_EX|unix.LOCK_NB) != nil {
			nf.Close()
			continue
		}
		setHolder(nf, who)
		l.node = nf
		return l, n, nil
	}
	l.release()
	if node > 0 {
		return nil, 0, fmt.Errorf("node %d is in use", node)
	}
	return nil, 0, fmt.Errorf("all %d nodes of this game are in use", maxNodes)
}

// share lets other players in, once setup and maintenance are done.
func (l *nodeLock) share() error {
	if !l.alone {
		return nil
	}
	l.game.Truncate(0)
	if err := unix.Flock(int(l.game.Fd()), unix.LOCK_SH); err != nil {
		return err
	}
	l.alone = false
	return nil
}

func (l *nodeLock) release() {
	if l.node != nil {
		l.node.Truncate(0)
		unix.Flock(int(l.node.Fd()), unix.LOCK_UN)
		l.node.Close()
	}
	if l.alone {
		l.game.Truncate(0)
	}
	unix.Flock(int(l.game.Fd()), unix.LOCK_UN)
	l.game.Close()
}

func openLock(dir string) (*os.File, error) {
	return os.OpenFile(filepath.Join(dir, lockFile), os.O_RDWR|os.O_CREATE, 0o644)
}

func setHolder(f *os.File, who string) {
	f.Truncate(0)
	f.WriteAt([]byte(who+"\n"), 0)
}

// lockHeld explains a failed lock: who holds the game exclusively, or,
// when no one does, which players share it.
func lockHeld(dir string, err error) error {
	if !errors.Is(err, unix.EWOULDBLOCK) {
		return err
	}
	holder, _ := os.ReadFile(filepath.Join(dir, lockFile))
	name, doing, ok := strings.Cut(strings.TrimSpace(string(holder)), "\t")
	if name == "" {
		if players := nodePlayers(dir); len(players) > 0 {
			return fmt.Errorf("%s playing this game right now", listPlayers(players))
		}
		name = "another player"
	}
	if !ok {
		doing = "is playing this game right now; this version allows one player at a time"
	}
	return fmt.Errorf("%s %s", name, doing)
}

// nodePlayers names the players on a multi-node game's nodes. A node
// whose lock is free is skipped, even if a session that crashed left its
// name behind.
func nodePlayers(dir string) []string {
	paths, _ := filepath.Glob(filepath.Join(dir, nodeLockPrefix+"*"))
	var names []string
	for _, p := range paths {
		f, err := os.Open(p)
		if err != nil {
			continue
		}
		if unix.Flock(int(f.Fd()), unix.LOCK_SH|unix.LOCK_NB) == nil {
			f.Close() // nobody holds it
			continue
		}
		b, _ := os.ReadFile(p)
		f.Close()
		if name := strings.TrimSpace(string(b)); name != "" {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names
}

func listPlayers(names []string) string {
	switch len(names) {
	case 1:
		return names[0] + " is"
	case 2:
		return names[0] + " and " + names[1] + " are"
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1] + " are"
}
