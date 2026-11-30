package dos

import (
	"os"
	"sync"
)

// DOS sharing modes (bits 4-6 of the open mode).
const (
	shareCompat    = 0
	shareDenyAll   = 1
	shareDenyWrite = 2
	shareDenyRead  = 3
	shareDenyNone  = 4
)

// Sharing modes are enforced with shared (read) locks on "token" bytes far
// beyond any offset a 32-bit DOS record lock can reach, so they never
// interfere with INT 21h AH=5Ch locks. Each open file holds a shared lock
// on the token for each thing it does or denies:
//
//	tokRead      open with read access
//	tokWrite     open with write access
//	tokDenyRead  denies read to others
//	tokDenyWrite denies write to others
//
// A new open is refused if any token it conflicts with is held by another
// open file (tested with an exclusive-lock probe). Because the locks are
// per open file, this works between handles in one Machine, between
// Machines in one process and (on Linux, via OFD locks) between processes.
// shareMu makes the test-then-lock sequence atomic within a process;
// between processes there's a small race window, which is acceptable.
//
// Compatibility mode is treated as deny-none.
const tokBase = int64(1) << 62

const (
	tokRead = tokBase + iota
	tokWrite
	tokDenyRead
	tokDenyWrite
)

var shareMu sync.Mutex

// acquireShare registers f's access and sharing mode, failing with DOS
// error 0x20 (sharing violation) if it conflicts with other opens.
func acquireShare(f *os.File, access, share byte) uint16 {
	reads, writes := access != accWrite, access != accRead
	denyR := share == shareDenyAll || share == shareDenyRead
	denyW := share == shareDenyAll || share == shareDenyWrite

	shareMu.Lock()
	defer shareMu.Unlock()
	checks := []struct {
		on  bool
		tok int64
	}{{reads, tokDenyRead}, {writes, tokDenyWrite}, {denyR, tokRead}, {denyW, tokWrite}}
	for _, c := range checks {
		if !c.on {
			continue
		}
		busy, err := locker.Conflicts(f, c.tok, 1)
		if err != nil {
			return 5
		}
		if busy {
			return 0x20
		}
	}
	holds := []struct {
		on  bool
		tok int64
	}{{reads, tokRead}, {writes, tokWrite}, {denyR, tokDenyRead}, {denyW, tokDenyWrite}}
	for _, h := range holds {
		if h.on {
			if err := locker.Lock(f, h.tok, 1, false); err != nil {
				locker.Release(f)
				return 0x20
			}
		}
	}
	return 0
}
