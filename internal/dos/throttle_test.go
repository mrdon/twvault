package dos

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// spinMachine runs a program that loops forever without waiting for
// anything (JMP $), as a game stuck in a bug would.
func spinMachine(t *testing.T) *Machine {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "SPIN.COM"), []byte{0xEB, 0xFE}, 0o644); err != nil {
		t.Fatal(err)
	}
	m, _ := newLoaderMachine(dir)
	if err := m.Load(`C:\SPIN.COM`, "", nil); err != nil {
		t.Fatal(err)
	}
	return m
}

func runFor(t *testing.T, m *Machine, d time.Duration) time.Duration {
	t.Helper()
	time.AfterFunc(d, m.Stop)
	start := time.Now()
	if err := m.Run(); !errors.Is(err, ErrStopped) {
		t.Fatalf("Run: %v", err)
	}
	return time.Since(start)
}

// MaxBusy holds a spinning program to its share of a core, and CPUTime
// reports what it used.
func TestMaxBusy(t *testing.T) {
	if testing.Short() {
		t.Skip("runs for a second")
	}
	free := spinMachine(t)
	runFor(t, free, 300*time.Millisecond)
	freeRate := float64(free.CPU.Cycles) / 0.3

	m := spinMachine(t)
	m.MaxBusy = 0.25
	wall := runFor(t, m, time.Second)
	busy := m.CPUTime()
	share := busy.Seconds() / wall.Seconds()
	rate := float64(m.CPU.Cycles) / wall.Seconds()
	t.Logf("free %.0f M instr/s; at 25%%: %.0f M instr/s, busy %v of %v (%.2f)",
		freeRate/1e6, rate/1e6, busy, wall, share)
	if share < 0.15 || share > 0.35 {
		t.Errorf("busy share %.2f, want about 0.25", share)
	}
	if rate > freeRate*0.45 {
		t.Errorf("throttled rate %.0f is not well below the free rate %.0f", rate, freeRate)
	}
}

// Idle time is not busy time: a program waiting for keys is not held
// back for the time it slept.
func TestCPUTimeExcludesSleep(t *testing.T) {
	m, _ := newLoaderMachine(t.TempDir())
	m.MaxBusy = 0.5
	m.throttle() // starts the window
	m.idle.wait(m.Console.In, 50*time.Millisecond)
	start := time.Now()
	m.throttle()
	if d := time.Since(start); d > 10*time.Millisecond {
		t.Errorf("throttled %v after sleeping", d)
	}
	if b := m.CPUTime(); b > 10*time.Millisecond {
		t.Errorf("CPUTime %v counts the sleep", b)
	}
}

// MaxInstructions ends a spinning program by instruction count, at the
// same point every run (a replay must end where the recording did).
func TestMaxInstructions(t *testing.T) {
	m := spinMachine(t)
	m.MaxInstructions = 1_000_000
	time.AfterFunc(10*time.Second, m.Stop) // a backstop, should it not
	if err := m.Run(); !errors.Is(err, ErrTooLong) {
		t.Fatalf("Run: %v", err)
	}
	if c := m.CPU.Cycles; c < 1_000_000 || c > 1_100_000 {
		t.Fatalf("stopped after %d instructions", c)
	}
}
