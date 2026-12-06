package dos

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/cpu"
)

func TestLockConflictSameMachine(t *testing.T) {
	m := newShareMachine(t, "")
	closeH(t, m, create(t, m, "REC.DAT"))
	h1 := open(t, m, "REC.DAT", 0x42)
	h2 := open(t, m, "REC.DAT", 0x42)
	if r, cf := lockH(t, m, h1, 0, 100, 50); cf {
		t.Fatalf("lock failed %X", r)
	}
	if r, cf := lockH(t, m, h2, 0, 120, 10); !cf || r != 0x21 {
		t.Fatalf("overlapping lock: AX=%X CF=%v", r, cf)
	}
	if _, cf := lockH(t, m, h2, 0, 150, 10); cf {
		t.Fatal("adjacent lock should succeed")
	}
	if r, cf := lockH(t, m, h1, 1, 100, 10); !cf || r != 0x21 {
		t.Fatal("unlock of unlocked range should fail")
	}
	if _, cf := lockH(t, m, h1, 1, 100, 50); cf {
		t.Fatal("unlock failed")
	}
	if _, cf := lockH(t, m, h2, 0, 120, 10); cf {
		t.Fatal("lock after unlock failed")
	}
	// closing a handle releases its locks
	closeH(t, m, h2)
	if _, cf := lockH(t, m, h1, 0, 120, 10); cf {
		t.Fatal("lock after close failed")
	}
}

func TestLockConflictTwoMachines(t *testing.T) {
	dir := t.TempDir()
	m1 := newShareMachine(t, dir)
	m2 := newShareMachine(t, dir)
	closeH(t, m1, create(t, m1, "REC.DAT"))
	h1 := open(t, m1, "REC.DAT", 0x42)
	h2 := open(t, m2, "rec.dat", 0x42)
	if _, cf := lockH(t, m1, h1, 0, 0, 10); cf {
		t.Fatal("lock failed")
	}
	if r, cf := lockH(t, m2, h2, 0, 5, 1); !cf || r != 0x21 {
		t.Fatalf("got AX=%X CF=%v, want lock violation", r, cf)
	}
	m1.files.closeAll()
	if _, cf := lockH(t, m2, h2, 0, 5, 1); cf {
		t.Fatal("lock after other machine exited failed")
	}
}

func TestSharingModes(t *testing.T) {
	dir := t.TempDir()
	m1 := newShareMachine(t, dir)
	m2 := newShareMachine(t, dir)
	closeH(t, m1, create(t, m1, "SHR.DAT"))
	h := open(t, m1, "SHR.DAT", 0x22) // read/write, deny write
	open(t, m2, "SHR.DAT", 0x40)      // read, deny none: ok
	putStr(m2, 0, "SHR.DAT")
	wantErr(t, m2, 0x3D42, 0x20) // write access denied
	wantErr(t, m2, 0x3D10, 0x20) // deny all while it's open
	closeH(t, m1, h)
	open(t, m2, "SHR.DAT", 0x42)
	putStr(m1, 0, "SHR.DAT")
	wantErr(t, m1, 0x3D12, 0x20) // deny all fails: others have it open
}

// TestLockHelperProcess is run as a child process by TestLockCrossProcess.
func TestLockHelperProcess(t *testing.T) {
	dir := os.Getenv("TW_LOCK_HELPER_DIR")
	if dir == "" {
		t.Skip("helper process only")
	}
	m := newShareMachine(t, dir)
	h := open(t, m, "REC.DAT", 0x42)
	if _, cf := lockH(t, m, h, 0, 10, 10); cf {
		t.Fatal("helper lock failed")
	}
	os.Stdout.WriteString("locked\n")
	bufio.NewReader(os.Stdin).ReadString('\n')
}

func TestLockCrossProcess(t *testing.T) {
	if !LocksSpanProcesses {
		t.Skip("locks don't span processes here")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "REC.DAT"), make([]byte, 100), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestLockHelperProcess$")
	cmd.Env = append(os.Environ(), "TW_LOCK_HELPER_DIR="+dir)
	stdin, _ := cmd.StdinPipe()
	stdout, _ := cmd.StdoutPipe()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer cmd.Wait()
	defer stdin.Close()
	line, _ := bufio.NewReader(stdout).ReadString('\n')
	if line != "locked\n" {
		t.Fatalf("helper said %q", line)
	}
	m := newShareMachine(t, dir)
	h := open(t, m, "REC.DAT", 0x42)
	if r, cf := lockH(t, m, h, 0, 15, 1); !cf || r != 0x21 {
		t.Fatalf("got AX=%X CF=%v, want lock violation", r, cf)
	}
	if _, cf := lockH(t, m, h, 0, 20, 1); cf {
		t.Fatal("non-overlapping lock failed")
	}
	putStr(m, 0, "REC.DAT")
	m.CPU.R[cpu.DX] = 0
	wantErr(t, m, 0x3D10, 0x20) // deny-all sharing across processes
}

// TestLockProbeProcess is run as a child process by
// TestLockSurvivesOtherHandleClose: it reports whether bytes 15-16 of
// REC.DAT are locked.
func TestLockProbeProcess(t *testing.T) {
	dir := os.Getenv("TW_LOCK_PROBE_DIR")
	if dir == "" {
		t.Skip("helper process only")
	}
	m := newShareMachine(t, dir)
	h := open(t, m, "REC.DAT", 0x42)
	if _, cf := lockH(t, m, h, 0, 15, 1); cf {
		os.Stdout.WriteString("locked\n")
	} else {
		os.Stdout.WriteString("free\n")
	}
}

// TestLockSurvivesOtherHandleClose checks that closing one handle of a
// file leaves the locks held through another handle in force for other
// processes. POSIX locks (macOS) would drop them all on the close.
func TestLockSurvivesOtherHandleClose(t *testing.T) {
	if !LocksSpanProcesses {
		t.Skip("locks don't span processes here")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "REC.DAT"), make([]byte, 100), 0o644); err != nil {
		t.Fatal(err)
	}
	probe := func() string {
		t.Helper()
		cmd := exec.Command(os.Args[0], "-test.run=^TestLockProbeProcess$")
		cmd.Env = append(os.Environ(), "TW_LOCK_PROBE_DIR="+dir)
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("probe: %v", err)
		}
		lines := strings.Fields(string(out))
		if len(lines) == 0 {
			t.Fatal("probe said nothing")
		}
		return lines[0]
	}
	m := newShareMachine(t, dir)
	h1 := open(t, m, "REC.DAT", 0x42)
	if _, cf := lockH(t, m, h1, 0, 10, 10); cf {
		t.Fatal("lock failed")
	}
	closeH(t, m, open(t, m, "REC.DAT", 0x42))
	if got := probe(); got != "locked" {
		t.Fatalf("after closing another handle the record is %s", got)
	}
	closeH(t, m, h1)
	if got := probe(); got != "free" {
		t.Fatalf("after closing the locking handle the record is %s", got)
	}
}

// TestCounterHelperProcess is run as a child process by
// TestLockedCounterAcrossProcesses: it adds 1 to the counter in COUNT.DAT
// counterRounds times, each under a record lock. While it holds the lock
// it also opens and closes another handle of the file, which must not
// let the lock go (see posixLocker).
func TestCounterHelperProcess(t *testing.T) {
	dir := os.Getenv("TW_COUNTER_DIR")
	if dir == "" {
		t.Skip("helper process only")
	}
	m := newShareMachine(t, dir)
	// Windows may refuse the first open of a file just written (error
	// 32, a sharing violation) while a virus scanner reads it; the
	// counting under locks is what's tested, so wait that out.
	var h uint16
	for try := 0; ; try++ {
		putStr(m, 0, "COUNT.DAT")
		m.CPU.S[cpu.DS], m.CPU.R[cpu.DX] = testSeg, 0
		r, cf := call(t, m, 0x3D42)
		if !cf {
			h = r
			break
		}
		if r != 32 || try == 50 {
			t.Fatalf("open COUNT.DAT: error %d", r)
		}
		time.Sleep(100 * time.Millisecond)
	}
	for range counterRounds {
		for {
			if _, cf := lockH(t, m, h, 0, 0, 8); !cf {
				break
			}
		}
		closeH(t, m, open(t, m, "COUNT.DAT", 0x40))
		seekH(t, m, h, 0, 0)
		n, err := strconv.Atoi(strings.TrimSpace(readH(t, m, h, 8)))
		if err != nil {
			t.Fatal(err)
		}
		seekH(t, m, h, 0, 0)
		writeH(t, m, h, fmt.Sprintf("%8d", n+1))
		if _, cf := lockH(t, m, h, 1, 0, 8); cf {
			t.Fatal("unlock failed")
		}
	}
	closeH(t, m, h)
}

const counterRounds = 300

// TestLockedCounterAcrossProcesses has two processes update one record
// under DOS record locks, as players' games do: no update may be lost.
func TestLockedCounterAcrossProcesses(t *testing.T) {
	if !LocksSpanProcesses {
		t.Skip("locks don't span processes here")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "COUNT.DAT"), []byte(fmt.Sprintf("%8d", 0)), 0o644); err != nil {
		t.Fatal(err)
	}
	var cmds []*exec.Cmd
	for range 2 {
		cmd := exec.Command(os.Args[0], "-test.run=^TestCounterHelperProcess$")
		cmd.Env = append(os.Environ(), "TW_COUNTER_DIR="+dir)
		cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		cmds = append(cmds, cmd)
	}
	for _, cmd := range cmds {
		if err := cmd.Wait(); err != nil {
			t.Fatalf("helper: %v", err)
		}
	}
	b, err := os.ReadFile(filepath.Join(dir, "COUNT.DAT"))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(b)); got != fmt.Sprint(2*counterRounds) {
		t.Fatalf("counter = %s, want %d", got, 2*counterRounds)
	}
}

// TestReadLockedRange checks reads of a range another handle has
// locked: refused with a lock violation where locks are mandatory, as
// under DOS SHARE (Windows), and allowed where they are advisory.
func TestReadLockedRange(t *testing.T) {
	if underWine() {
		t.Skip("Wine doesn't enforce locks on reads")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "REC.DAT"), make([]byte, 100), 0o644); err != nil {
		t.Fatal(err)
	}
	m1 := newShareMachine(t, dir)
	m2 := newShareMachine(t, dir)
	h1 := open(t, m1, "REC.DAT", 0x42)
	h2 := open(t, m2, "REC.DAT", 0x42)
	if _, cf := lockH(t, m1, h1, 0, 0, 10); cf {
		t.Fatal("lock failed")
	}
	c := m2.CPU
	c.R[cpu.BX], c.R[cpu.CX] = h2, 10
	c.S[cpu.DS], c.R[cpu.DX] = testSeg, 0x200
	r, cf := call(t, m2, 0x3F00)
	if runtime.GOOS == "windows" {
		if !cf || r != 0x21 {
			t.Fatalf("read: AX=%X CF=%v, want lock violation", r, cf)
		}
	} else if cf || r != 10 {
		t.Fatalf("read: AX=%X CF=%v, want 10 bytes", r, cf)
	}
}

// newShareMachine is a test machine with SHARE semantics (multinode).
func newShareMachine(t *testing.T, root string) *Machine {
	t.Helper()
	m := newTestMachine(t, root)
	m.Share = true
	return m
}

// TestNoShareIgnoresModes checks DOS-without-SHARE semantics: a second
// deny-write open of a file still succeeds (Ultimate Universe relies on it).
func TestNoShareIgnoresModes(t *testing.T) {
	m := newTestMachine(t, "")
	closeH(t, m, create(t, m, "SHIP.DAT"))
	open(t, m, "SHIP.DAT", 0x22)
	open(t, m, "SHIP.DAT", 0x22)
}
