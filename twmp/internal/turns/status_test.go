package turns

import (
	"os"
	"testing"
)

// The turns left follow the status events of a captured 1.03d session,
// fed in odd-sized pieces as the stream arrives; a reader that falls
// behind gets the latest count.
func TestTurnsWatch(t *testing.T) {
	b, err := os.ReadFile("../replays/testdata/103d_trades.events.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	w := newTurnsWatch()
	if _, ok := w.get(); ok || w.used() != nil {
		t.Fatal("turns known before any event")
	}
	for len(b) > 0 {
		n := min(len(b), 97)
		w.Write(b[:n])
		b = b[n:]
	}
	if left, ok := w.get(); !ok || left != 35 {
		t.Errorf("turns left = %d, %v; want 35", left, ok)
	}
	if u := w.used(); u == nil || *u != 55-35 {
		t.Errorf("turns used = %v, want 20", u)
	}
	select {
	case left := <-w.changed:
		if left != 35 {
			t.Errorf("reader got %d, want the latest, 35", left)
		}
	default:
		t.Error("no change for the reader")
	}
}
