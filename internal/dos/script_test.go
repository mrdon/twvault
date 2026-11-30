package dos

import (
	"testing"
	"time"
)

func TestTypeWhenIdle(t *testing.T) {
	in := NewInput()
	var tr idleTracker
	tr.batch = true
	tr.script = []byte("NZ")

	// Polls interleaved with other service calls: the program is working.
	for i := 0; i < 100; i++ {
		tr.active()
		tr.poll(in)
	}
	if _, ok := in.peek(); ok {
		t.Fatal("key typed while the program was busy")
	}
	// Only polls, but not yet quiet for long enough.
	for i := 0; i < 2*idlePollThreshold; i++ {
		tr.poll(in)
	}
	if _, ok := in.peek(); ok {
		t.Fatal("key typed before the quiet period")
	}
	deadline := time.Now().Add(2 * scriptQuiet)
	for time.Now().Before(deadline) {
		if _, ok := in.peek(); ok {
			break
		}
		tr.poll(in)
		time.Sleep(time.Millisecond)
	}
	if b, ok := in.get(); !ok || b != 'N' {
		t.Fatalf("got %q %v, want N", b, ok)
	}
	if _, ok := in.peek(); ok {
		t.Fatal("more than one key typed at once")
	}
	if len(tr.script) != 1 {
		t.Fatalf("script left %q", tr.script)
	}
}
