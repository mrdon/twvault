package twtext

import (
	"testing"

	"github.com/mrdon/twvault/internal/events"
)

// A 1.03d session with another trader's fighter in 846 (593 warps to
// 423, 423 to 846): probes destroyed past 423 on their way to 936 and
// to 846 itself, one reaching 423, then from 423 two destroyed on their
// first hop, which show no sector at all.
func TestProbeDestroyed(t *testing.T) {
	got := decodeSession(t, "103d_probe_destroyed.jsonl", events.TypeScan)
	golden(t, "103d_probe_destroyed.want", got)
}
